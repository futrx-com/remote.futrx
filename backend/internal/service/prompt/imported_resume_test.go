package prompt

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/service/audit"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

func importedChat(t *testing.T, provider harness.ProviderID, owner string) *handoffFixture {
	t.Helper()
	ctx := context.Background()
	f := newHandoffFixture(t)
	meta, err := f.store.Update(ctx, f.id, func(m *chat.Meta) { m.Provider = provider; m.SetSessionID(provider, "original") })
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range []chat.Event{
		{Type: "user", Text: "old request"},
		{Type: "tool_use_end", Output: strings.Repeat("x", 1<<20)},
		{Type: "complete", Provider: provider, AccountID: owner, Status: "completed", Native: &harness.NativeEnvelope{Method: "turn/completed", ThreadID: "original", TurnID: "cursor"}},
	} {
		e.T, e.TurnID = int64(i+1), "original-run"
		if _, err := f.store.AppendEvent(ctx, f.id, e); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := f.store.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO conversation_imports(chat_id,branch_id,fingerprint,last_seq,status)
		SELECT id,active_branch_id,'source',3,'complete' FROM chats WHERE id=?`, f.id)
	if err != nil {
		t.Fatal(err)
	}
	if err = sqlitechat.SeedLegacySessionsTx(ctx, tx, meta, 3); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	f.timestamp = 3
	return f
}

type recoveryAudit struct {
	audit.Nop
	account  string
	provider string
}

func (r recoveryAudit) VisitQuery(_ context.Context, q audit.Query, visit func(audit.Entry) error) error {
	provider := r.provider
	if provider == "" {
		provider = "codex"
	}
	return visit(audit.Success(audit.ActionAgentRunComplete, audit.Target{Type: audit.TargetChat, ID: q.Target}, audit.Meta{"runId": "original-run", "provider": provider, "accountId": r.account}))
}

func TestImportedChatVerifiesOnlySelectedAccount(t *testing.T) {
	f := importedChat(t, harness.ProviderCodex, "")
	f.service.audit = recoveryAudit{account: "owner"}
	if err := f.run(t, harness.ProviderCodex, "other", "continue"); !errors.Is(err, harness.ErrUnverifiedSession) || len(f.codex.requests) != 0 {
		t.Fatalf("wrong account dispatched: %v", err)
	}
	if err := f.run(t, harness.ProviderCodex, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	r := f.codex.requests[0]
	if r.ResumeID != "original" || r.RequireAccountHome || strings.Contains(r.Prompt, strings.Repeat("x", 100)) {
		t.Fatal("original session was not resumed from its bookmark")
	}
	if err := f.run(t, harness.ProviderCodex, "owner", "next"); err != nil {
		t.Fatal(err)
	}
	if r := f.codex.requests[1]; r.ResumeID != "original" || r.Prompt != "next" {
		t.Fatalf("match was not remembered: %+v", r)
	}
}

func TestMissingImportedSessionDoesNotStartNewThread(t *testing.T) {
	f := importedChat(t, harness.ProviderClaude, "")
	f.claude.missing = true
	if err := f.run(t, harness.ProviderClaude, "first", "continue"); !errors.Is(err, harness.ErrUnverifiedSession) {
		t.Fatal(err)
	}
	if len(f.claude.requests) != 1 || !f.claude.requests[0].RequireAccountHome || f.claude.requests[0].ResumeID != "original" {
		t.Fatal("missing thread was silently replayed")
	}
	if err := f.run(t, harness.ProviderClaude, "second", "continue"); err != nil {
		t.Fatal(err)
	}
	if r := f.claude.requests[1]; r.ResumeID != "original" || !r.RequireAccountHome {
		t.Fatal("unverified attempt consumed original bookmark")
	}
}

func TestRecoverAlreadyRewoundImport(t *testing.T) {
	f := importedChat(t, harness.ProviderCodex, "")
	for _, e := range []chat.Event{{Type: "user", T: 10, Text: "discarded"}, {Type: "error", T: 11, Message: "failed"}} {
		if _, err := f.store.AppendEvent(context.Background(), f.id, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.RewindBranch(context.Background(), f.id, 10); err != nil {
		t.Fatal(err)
	}
	// Reproduce a failed fresh-thread replay already saved by 0.39.1.
	state, _ := json.Marshal(map[string]any{`["codex","owner"]`: map[string]any{"nativeSessionId": "failed-thread", "historyThroughSeq": 0, "state": "uncertain"}})
	if _, err := f.store.DB().Exec("UPDATE chats SET sessions_json=? WHERE id=?", state, f.id); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harness.ProviderCodex, "owner", "retry"); err != nil {
		t.Fatal(err)
	}
	r := f.codex.requests[0]
	if !r.Fork || r.NativeCheckpoint != "cursor" || r.ResumeID != "original" || r.Prompt != "retry" {
		t.Fatalf("incorrect rewind boundary: %+v", r)
	}
}

func TestSameProviderFreshHistoryFitsTransport(t *testing.T) {
	f := newHandoffFixture(t)
	f.service.handoffBudgets = fixedBudgets{harness.ProviderCodex: 2_000_000}
	// A long repeated string can fit a model's token budget while exceeding the wire limit.
	if _, err := f.store.AppendEvent(context.Background(), f.id, chat.Event{Type: "tool_use_end", Provider: harness.ProviderCodex, Output: strings.Repeat("a", (1<<20)+1)}); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harness.ProviderCodex, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	if len(f.codex.summaries) < 2 || len(f.codex.requests) != 1 || !strings.Contains(f.codex.requests[0].Prompt, "portable summary") {
		t.Fatal("oversized same-provider replay did not compact")
	}
	for _, r := range f.codex.summaries {
		if len(r.Prompt) > 1<<20 || r.AccountID != "owner" {
			t.Fatal("invalid summary request")
		}
	}
}

type deletedAccount struct{}

func (deletedAccount) Resolve(context.Context, harness.ProviderID, string) (string, error) {
	return "", harnessauth.ErrAccountNotFound
}

func TestDeletedImportedAccountKeepsOriginalSession(t *testing.T) {
	f := importedChat(t, harness.ProviderClaude, "owner")
	f.service.accountAccess = deletedAccount{}
	if err := f.run(t, harness.ProviderClaude, "owner", "continue"); !errors.Is(err, harnessauth.ErrAccountNotFound) || len(f.claude.requests) != 0 {
		t.Fatalf("deleted account dispatched: %v", err)
	}
	f.service.accountAccess = nil
	if err := f.run(t, harness.ProviderClaude, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	if r := f.claude.requests[0]; r.ResumeID != "original" || r.RequireAccountHome {
		t.Fatal("recorded account was not recovered")
	}
}

func TestImportedMiniMaxNeedsAccountEvidence(t *testing.T) {
	f := importedChat(t, harness.ProviderMiniMax, "")
	mini := &switchingProvider{id: harness.ProviderMiniMax}
	registry := harness.NewRegistry()
	f.service.harnesses = registry
	if err := registry.Register(mini); err != nil {
		t.Fatal(err)
	}
	f.service.audit = recoveryAudit{account: "owner", provider: "minimax"}
	if err := f.run(t, harness.ProviderMiniMax, "other", "hi"); !errors.Is(err, harness.ErrUnverifiedSession) || len(mini.requests) != 0 {
		t.Fatalf("shared MiniMax home accepted mismatched account: %v", err)
	}
	if err := f.run(t, harness.ProviderMiniMax, "owner", "hi"); err != nil {
		t.Fatal(err)
	}
	if r := mini.requests[0]; r.RequireAccountHome || r.ResumeID != "original" {
		t.Fatal("MiniMax lost its verified saved thread")
	}
}

func TestClaudeImportRewindUsesTerminalAssistantUUID(t *testing.T) {
	for _, tc := range []struct {
		stop string
		ok   bool
	}{{"end_turn", true}, {"tool_use", false}} {
		t.Run(tc.stop, func(t *testing.T) {
			f := importedChat(t, harness.ProviderClaude, "owner")
			// Claude's result UUID is distinct from the terminal assistant UUID.
			db := f.store.DB()
			_, err := db.Exec(`UPDATE events SET payload_json=json_set(payload_json,'$.native',json_object('method','assistant','threadId','original','payload',
				json_object('type','assistant','session_id','original','uuid','assistant-cursor','message',json_object('content',json_array(json_object('type','text')),'stop_reason',?)))) WHERE seq=2`, tc.stop)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec(`UPDATE events SET payload_json=json_set(payload_json,'$.native.method','result','$.native.itemId','wrong-result') WHERE seq=3`); err != nil {
				t.Fatal(err)
			}
			if _, err = f.store.AppendEvent(context.Background(), f.id, chat.Event{T: 4, Type: "user", Text: "discarded"}); err != nil {
				t.Fatal(err)
			}
			if err = f.store.RewindBranch(context.Background(), f.id, 4); err != nil {
				t.Fatal(err)
			}
			err = f.run(t, harness.ProviderClaude, "owner", "continue")
			if !tc.ok {
				if !errors.Is(err, harness.ErrUnverifiedSession) || len(f.claude.requests) != 0 {
					t.Fatal("unverified rewind was delivered", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if r := f.claude.requests[0]; !r.Fork || r.NativeCheckpoint != "assistant-cursor" {
				t.Fatalf("wrong Claude rewind: %+v", r)
			}
		})
	}
}
