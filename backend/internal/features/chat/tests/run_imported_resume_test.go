package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"

	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

func importedChat(t *testing.T, provider harnessservice.ProviderID, owner string) *handoffFixture {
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
		{Type: "complete", Provider: provider, AccountID: owner, Status: "completed", Native: &harnessservice.NativeEnvelope{Method: "turn/completed", ThreadID: "original", TurnID: "cursor"}},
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
	if err = storage.SeedLegacySessionsTx(ctx, tx, meta, 3); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	f.timestamp = 3
	return f
}

type recoveryAudit struct {
	coreaudit.Nop
	account  string
	provider string
}

func (r recoveryAudit) VisitQuery(_ context.Context, q coreaudit.Query, visit func(coreaudit.Entry) error) error {
	provider := r.provider
	if provider == "" {
		provider = "codex"
	}
	return visit(coreaudit.Success(coreaudit.ActionAgentRunComplete, coreaudit.Target{Type: coreaudit.TargetChat, ID: q.Target}, coreaudit.Meta{"runId": "original-run", "provider": provider, "accountId": r.account}))
}

func TestImportedChatVerifiesOnlySelectedAccount(t *testing.T) {
	f := importedChat(t, harnessservice.ProviderCodex, "")
	f.audit = recoveryAudit{account: "owner"}
	if err := f.run(t, harnessservice.ProviderCodex, "other", "continue"); !errors.Is(err, harness.ErrUnverifiedSession) || len(f.codex.requests) != 0 {
		t.Fatalf("wrong account dispatched: %v", err)
	}
	if err := f.run(t, harnessservice.ProviderCodex, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	r := f.codex.requests[0]
	if r.ResumeID != "original" || r.RequireAccountHome || strings.Contains(r.Prompt, strings.Repeat("x", 100)) {
		t.Fatal("original session was not resumed from its bookmark")
	}
	if err := f.run(t, harnessservice.ProviderCodex, "owner", "next"); err != nil {
		t.Fatal(err)
	}
	if r := f.codex.requests[1]; r.ResumeID != "original" || r.Prompt != "next" {
		t.Fatalf("match was not remembered: %+v", r)
	}
}

func TestMissingImportedSessionDoesNotStartNewThread(t *testing.T) {
	f := importedChat(t, harnessservice.ProviderClaude, "")
	f.claude.missing = true
	if err := f.run(t, harnessservice.ProviderClaude, "first", "continue"); !errors.Is(err, harness.ErrUnverifiedSession) {
		t.Fatal(err)
	}
	if len(f.claude.requests) != 1 || !f.claude.requests[0].RequireAccountHome || f.claude.requests[0].ResumeID != "original" {
		t.Fatal("missing thread was silently replayed")
	}
	if err := f.run(t, harnessservice.ProviderClaude, "second", "continue"); err != nil {
		t.Fatal(err)
	}
	if r := f.claude.requests[1]; r.ResumeID != "original" || !r.RequireAccountHome {
		t.Fatal("unverified attempt consumed original bookmark")
	}
}

func TestRecoverAlreadyRewoundImport(t *testing.T) {
	f := importedChat(t, harnessservice.ProviderCodex, "")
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
	if err := f.run(t, harnessservice.ProviderCodex, "owner", "retry"); err != nil {
		t.Fatal(err)
	}
	r := f.codex.requests[0]
	if !r.Fork || r.NativeCheckpoint != "cursor" || r.ResumeID != "original" || r.Prompt != "retry" {
		t.Fatalf("incorrect rewind boundary: %+v", r)
	}
}

func TestOversizedFreshHistoryStagesWithoutANativeSource(t *testing.T) {
	f := newHandoffFixture(t)
	output := strings.Repeat("a", (1<<20)+1)
	if _, err := f.store.AppendEvent(context.Background(), f.id, chat.Event{Type: "tool_use_end", Provider: harnessservice.ProviderCodex, AccountID: "owner", Output: output}); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harnessservice.ProviderCodex, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	if len(f.codex.requests) != 1 || len(f.codex.exports) != 0 {
		t.Fatal("expected a single fresh receiver turn")
	}
	got := f.codex.requests[0]
	if got.Fork || got.ResumeID != "" || got.Prompt != "continue" || !strings.Contains(got.HistoryPrefix, output) {
		t.Fatal("fresh receiver did not stage the retained history separately")
	}
}

type deletedAccount struct{}

func (deletedAccount) Resolve(context.Context, harnessservice.ProviderID, string) (string, error) {
	return "", harnessauth.ErrAccountNotFound
}

func TestDeletedImportedAccountKeepsOriginalSession(t *testing.T) {
	f := importedChat(t, harnessservice.ProviderClaude, "owner")
	f.accountAccess = deletedAccount{}
	if err := f.run(t, harnessservice.ProviderClaude, "owner", "continue"); !errors.Is(err, harnessauth.ErrAccountNotFound) || len(f.claude.requests) != 0 {
		t.Fatalf("deleted account dispatched: %v", err)
	}
	f.accountAccess = nil
	if err := f.run(t, harnessservice.ProviderClaude, "owner", "continue"); err != nil {
		t.Fatal(err)
	}
	if r := f.claude.requests[0]; r.ResumeID != "original" || r.RequireAccountHome {
		t.Fatal("recorded account was not recovered")
	}
}

func TestImportedMiniMaxNeedsAccountEvidence(t *testing.T) {
	f := importedChat(t, harnessservice.ProviderID("minimax"), "")
	mini := &switchingProvider{id: harnessservice.ProviderID("minimax")}
	registry := harnessservice.NewRegistry()
	f.harnesses = registry
	if err := registry.Register(mini); err != nil {
		t.Fatal(err)
	}
	f.audit = recoveryAudit{account: "owner", provider: "minimax"}
	if err := f.run(t, harnessservice.ProviderID("minimax"), "other", "hi"); !errors.Is(err, harness.ErrUnverifiedSession) || len(mini.requests) != 0 {
		t.Fatalf("shared MiniMax home accepted mismatched account: %v", err)
	}
	if err := f.run(t, harnessservice.ProviderID("minimax"), "owner", "hi"); err != nil {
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
			f := importedChat(t, harnessservice.ProviderClaude, "owner")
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
			err = f.run(t, harnessservice.ProviderClaude, "owner", "continue")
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
