package prompt

import (
	"context"
	"errors"
	"strings"
	"testing"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/claude"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codex"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/service/audit"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

func seedPostImportCheckpoint(t *testing.T, f *handoffFixture, account string, provider harness.ProviderID, cursor string) {
	t.Helper()
	ctx := context.Background()
	r, err := f.store.PrepareRun(ctx, chat.RunPreparation{ChatID: f.id, Provider: provider, AccountID: account, RunID: "later", ForceFresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.store.RecordRunInput(ctx, r.RunReference, "direct"); err != nil {
		t.Fatal(err)
	}
	if err = f.store.AcceptRunInput(ctx, r.RunReference, chat.InputAcceptance{NativeSessionID: "later-thread", Evidence: "test_ack"}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []chat.Event{{Type: "user", Text: "retained post-import question"}, {Type: "assistant_text", Text: "retained answer"}, {Type: "complete", Status: "completed"}} {
		f.timestamp++
		row.T = f.timestamp
		row.TurnID = "later"
		row.AccountID = account
		row.Provider = provider
		if _, err = f.store.AppendEvent(ctx, f.id, row); err != nil {
			t.Fatal(err)
		}
	}
	if err = f.store.FinishRun(ctx, r.RunReference, chat.RunOutcome{Status: "completed", NativeSessionID: "later-thread", NativeCheckpoint: cursor}); err != nil {
		t.Fatal(err)
	}
}

type conflictingImportAudit struct{ audit.Nop }

func (conflictingImportAudit) VisitQuery(ctx context.Context, q audit.Query, visit func(audit.Entry) error) error {
	for _, owner := range []string{"owner", "receiver"} {
		if err := (recoveryAudit{account: owner}).VisitQuery(ctx, q, visit); err != nil {
			return err
		}
	}
	return nil
}

type unavailableImportAudit struct{ audit.Nop }

func (unavailableImportAudit) VisitQuery(context.Context, audit.Query, func(audit.Entry) error) error {
	return errors.New("audit read failed")
}

type accountHomeReceiver struct{ *switchingProvider }

func (p *accountHomeReceiver) Run(ctx context.Context, r harness.RunRequest, emit func(harness.Event)) error {
	if r.RequireAccountHome {
		return harness.ErrUnverifiedSession
	}
	return p.switchingProvider.Run(ctx, r, emit)
}

func TestImportedHandoffOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, scenario, owner, giver, receiver string
		wantErr, resumeImport                  bool
	}{
		{"different owner in audit", "audit", "owner", "owner", "receiver", false, false},
		{"different owner in completion", "stored", "owner", "owner", "receiver", false, false},
		{"return to imported owner proven by audit", "audit", "receiver", "owner", "receiver", false, true},
		{"return to imported owner in completion", "stored", "receiver", "owner", "receiver", false, true},
		{"no newer giver evidence", "audit", "owner", "", "receiver", true, false},
		{"audit store failed", "auditError", "owner", "owner", "receiver", true, false},
		{"unverifiable imported account home", "unknown", "owner", "owner", "receiver", true, false},
		{"conflicting audit owners", "conflict", "owner", "owner", "receiver", true, false},
		{"newer accepted turn without a native checkpoint", "noCursor", "owner", "owner", "receiver", false, false},
		{"missing giver file", "missing", "owner", "owner", "receiver", false, false},
		{"receiver rejects initial handoff before work", "overflow", "owner", "owner", "receiver", false, false},
		{"giver-specific proof missing for another historical owner", "third", "original-owner", "third-giver", "receiver", true, false},
		{"import lacks fork cursor", "noImportCursor", "owner", "owner", "receiver", false, false},
		{"cannot fork on receiver", "noFork", "owner", "owner", "receiver", false, false},
		{"original owner cannot fork here", "noForkOriginal", "receiver", "owner", "receiver", true, false},
		{"giver access revoked", "revoked", "owner", "owner", "receiver", true, false},
		{"receiver access revoked", "receiverRevoked", "owner", "owner", "receiver", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			owner := ""
			if tc.scenario == "stored" {
				owner = tc.owner
			}
			f := importedChat(t, harness.ProviderCodex, owner)
			r := &accountHomeReceiver{switchingProvider: f.codex}
			registry := harness.NewRegistry()
			for _, v := range []harness.Provider{r, f.claude} {
				if err := registry.Register(v); err != nil {
					t.Fatal(err)
				}
			}
			f.service.harnesses = registry
			deps := compaction.Dependencies{Providers: registry, Windows: handoffWindow(4 << 20)}
			if tc.scenario == "revoked" {
				deps.Accounts = unavailableGiverAccount{}
			}
			if tc.scenario == "receiverRevoked" {
				f.service.accountAccess = deletedAccount{}
			}
			f.service.compactions = compaction.New(deps)
			switch tc.scenario {
			case "conflict":
				f.service.audit = conflictingImportAudit{}
			case "auditError":
				f.service.audit = unavailableImportAudit{}
			case "unknown":
				f.service.audit = audit.Nop{}
			default:
				f.service.audit = recoveryAudit{account: tc.owner}
			}
			if tc.giver != "" {
				cursor := "latest-cursor"
				if tc.scenario == "noCursor" {
					cursor = ""
				}
				seedPostImportCheckpoint(t, f, tc.giver, f.codex.id, cursor)
			}
			f.timestamp++
			cut := f.timestamp
			if _, err := f.store.AppendEvent(ctx, f.id, chat.Event{Type: "user", Provider: f.codex.id, AccountID: tc.giver, Text: "discarded request", T: cut}); err != nil {
				t.Fatal(err)
			}
			if err := f.store.RewindBranch(ctx, f.id, cut); err != nil {
				t.Fatal(err)
			}
			if tc.scenario == "missing" {
				r.summaryErr = harness.ErrSessionNotFound
			}
			if tc.scenario == "overflow" {
				r.rejectMarkers = []string{"excessive direct export"}
				r.directText = "excessive direct export"
				r.summaryText = "codex native history"
			}
			if tc.scenario == "noFork" || tc.scenario == "noForkOriginal" {
				fac, err := codex.NewFactory()
				if err != nil {
					t.Fatal(err)
				}
				desc := fac.Descriptor()
				desc.Features.Sessions.Fork = false
				f.service.harnessPolicy = testHarnessPolicy{"codex": desc}
			}
			if tc.scenario == "noImportCursor" {
				_, err := f.store.DB().Exec("UPDATE events SET payload_json=json_remove(payload_json,'$.native.turnId') WHERE seq=3 AND event_type='complete'")
				if err != nil {
					t.Fatal(err)
				}
			}
			err := f.run(t, f.codex.id, tc.receiver, "send once")
			if tc.wantErr {
				if err == nil || len(r.requests) != 0 {
					t.Fatalf("unsafe delivery: err=%v turns=%d", err, len(r.requests))
				}
				if tc.scenario == "revoked" && (len(r.exports) != 0 || !strings.Contains(err.Error(), "access denied")) {
					t.Fatalf("giver access: err=%v exports=%d", err, len(r.exports))
				}
				return
			}
			count := 1
			if tc.scenario == "overflow" {
				count = 2
			}
			if tc.scenario == "noCursor" {
				count = 0
			}
			if err != nil || len(r.requests) != 1 || len(r.exports) != count {
				t.Fatalf("err=%v turns=%d exports=%d", err, len(r.requests), len(r.exports))
			}
			req := r.requests[0]
			if tc.resumeImport {
				if !req.Fork || req.ResumeID != "original" || req.NativeCheckpoint != "cursor" {
					t.Fatalf("lost receiver checkpoint: resume=%q cursor=%q", req.ResumeID, req.NativeCheckpoint)
				}
			} else if req.Fork || req.ResumeID != "" || req.NativeCheckpoint != "" {
				t.Fatalf("borrowed receiver checkpoint: %q", req.ResumeID)
			}
			if len(r.exports) > 0 {
				src := r.exports[0]
				if src.AccountID != tc.giver || src.ResumeID != "later-thread" || src.NativeCheckpoint != "latest-cursor" {
					t.Fatal("incorrect giver")
				}
			}
			want := "codex native history"
			if tc.scenario == "noCursor" || tc.scenario == "missing" {
				want = "retained post-import question"
			}
			content := req.Prompt + req.HistoryPrefix
			if req.AccountID != tc.receiver || strings.Count(content, "send once") != 1 || strings.Contains(content, "discarded request") || !strings.Contains(content, want) {
				t.Fatal("incorrect giver or receiver history")
			}
		})
	}
}

func TestImportedHandoffAcrossHarnesses(t *testing.T) {
	for _, factory := range []func() (harnessmodule.Factory, error){codex.NewFactory, claude.NewFactory, minimax.NewFactory, kimi.NewFactory, antigravity.NewFactory} {
		fac, err := factory()
		if err != nil {
			t.Fatal(err)
		}
		desc := fac.Descriptor()
		t.Run(string(desc.ID), func(t *testing.T) {
			ctx := context.Background()
			f := importedChat(t, desc.ID, "")
			f.service.audit = recoveryAudit{account: "owner", provider: string(desc.ID)}
			adapter := &switchingProvider{id: desc.ID, noExport: desc.ID == harness.ProviderAntigravity, nativeCheckpoints: desc.Features.Sessions.Fork}
			reg := harness.NewRegistry()
			if err := reg.Register(adapter); err != nil {
				t.Fatal(err)
			}
			f.service.harnesses = reg
			f.service.harnessPolicy = testHarnessPolicy{string(desc.ID): desc}
			f.service.compactions = compaction.New(compaction.Dependencies{Providers: reg})
			if _, err := f.store.Update(ctx, f.id, func(m *chat.Meta) { m.ProjectID = "test-project" }); err != nil {
				t.Fatal(err)
			}
			cursor := ""
			if desc.Features.Sessions.Fork {
				cursor = "latest-cursor"
			}
			seedPostImportCheckpoint(t, f, "owner", desc.ID, cursor)
			f.timestamp++
			if _, err := f.store.AppendEvent(ctx, f.id, chat.Event{Type: "user", Provider: desc.ID, AccountID: "owner", Text: "discarded future", T: f.timestamp}); err != nil {
				t.Fatal(err)
			}
			if err := f.store.RewindBranch(ctx, f.id, f.timestamp); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, desc.ID, "receiver", "actual request"); err != nil {
				t.Fatal(err)
			}
			if len(adapter.requests) != 1 {
				t.Fatal("not exactly one accepted request")
			}
			r := adapter.requests[0]
			text := r.Prompt + r.HistoryPrefix
			want := "retained post-import question"
			if cursor != "" {
				want = string(desc.ID) + " native history"
				if len(adapter.exports) != 1 || adapter.exports[0].AccountID != "owner" || adapter.exports[0].NativeCheckpoint != cursor {
					t.Fatal("wrong native source")
				}
			}
			if r.AccountID != "receiver" || r.ResumeID != "" || !strings.Contains(text, want) || strings.Contains(text, "discarded future") || strings.Count(text, "actual request") != 1 {
				t.Fatal("incorrect receiver context")
			}
		})
	}
}
