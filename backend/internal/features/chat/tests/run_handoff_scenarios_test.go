package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

func TestHandoffRouting(t *testing.T) {
	for _, imported := range []bool{false, true} {
		for _, branch := range []string{"head", "rewind", "fork"} {
			for _, destination := range []string{"sameAccount", "otherAccount", "otherHarness"} {
				for _, giverQuota := range []bool{false, true} {
					t.Run(fmt.Sprintf("imported=%v/%s/%s/giverQuota=%v", imported, branch, destination, giverQuota), func(t *testing.T) {
						testHandoffRoute(t, imported, branch, destination, giverQuota)
					})
				}
			}
		}
	}
}

func testHandoffRoute(t *testing.T, imported bool, branch, destination string, giverQuota bool) {
	ctx := context.Background()
	var f *handoffFixture
	if imported {
		f = importedChat(t, harnessservice.ProviderCodex, "")
		f.audit = recoveryAudit{account: "giver"}
	} else {
		f = newHandoffFixture(t)
	}
	f.codex.nativeCheckpoints = true
	if err := f.run(t, f.codex.id, "giver", "last completed turn"); err != nil {
		t.Fatal(err)
	}
	rewindAt := f.timestamp + 1
	var forkAt int64
	if branch == "fork" {
		// Capture the actual branch head, including the internal native checkpoint.
		if err := f.store.DB().QueryRow("SELECT b.last_seq FROM chats c JOIN branches b ON b.id=c.active_branch_id WHERE c.id=?", f.id).Scan(&forkAt); err != nil {
			t.Fatal(err)
		}
	}
	if giverQuota {
		f.codex.errorAfterInput = harnessservice.ErrCompactionQuota
		if err := f.run(t, f.codex.id, "giver", "later failed turn"); !errors.Is(err, harnessservice.ErrCompactionQuota) {
			t.Fatalf("giver quota error = %v", err)
		}
		f.codex.errorAfterInput = nil
	}
	switch branch {
	case "rewind":
		if !giverQuota {
			f.timestamp = rewindAt
			if _, err := f.store.AppendEvent(ctx, f.id, chat.Event{Type: "user", T: rewindAt, Text: "discarded draft", Provider: f.codex.id, AccountID: "giver"}); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.store.RewindBranch(ctx, f.id, rewindAt); err != nil {
			t.Fatal(err)
		}
	case "fork":
		meta, err := f.store.ForkChat(ctx, f.id, chat.Meta{ID: "fedcba123456", Provider: f.codex.id, Cwd: t.TempDir()}, forkAt)
		if err != nil {
			t.Fatal(err)
		}
		f.id = meta.ID
	}

	receiver, account := f.codex, "giver"
	switch destination {
	case "otherAccount":
		account = "receiver"
	case "otherHarness":
		receiver, account = f.claude, "receiver"
	}
	before := len(receiver.requests)
	if err := f.run(t, receiver.id, account, "continue test"); err != nil {
		t.Fatal(err)
	}
	if got := len(receiver.requests) - before; got != 1 {
		t.Fatalf("receiver got %d requests, want one", got)
	}
	req := receiver.requests[before]
	context := req.HistoryPrefix + req.Prompt
	if req.AccountID != account || strings.Count(context, "continue test") != 1 {
		t.Fatal("the selected account did not receive the new message exactly once")
	}
	if strings.Contains(context, "discarded draft") || (branch != "head" && strings.Contains(context, "later failed turn")) {
		t.Fatal("history includes a discarded message")
	}
}

type receiverWithQuota struct {
	*switchingProvider
	exhausted bool
	turns     int
}

func (p *receiverWithQuota) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.turns++
	if p.exhausted {
		return emitQuotaFailure(emit)
	}
	return p.switchingProvider.Run(ctx, req, emit)
}

func emitQuotaFailure(emit func(harnessservice.Event)) error {
	emit(harnessservice.Event{Type: harnessservice.EventRunFailed, Subtype: "quota_limit", Message: "You've hit your usage limit"})
	return harnessservice.ErrRunFailed
}

func TestHandoffCredits(t *testing.T) {
	for _, route := range []string{"crossHarness", "importedRewindSwitchAccount"} {
		for _, oversized := range []bool{false, true} {
			for _, giverOut := range []bool{false, true} {
				for _, receiverOut := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/oversized=%v/giverOut=%v/receiverOut=%v", route, oversized, giverOut, receiverOut), func(t *testing.T) {
						testHandoffCredits(t, route, oversized, giverOut, receiverOut)
					})
				}
			}
		}
	}
}

func testHandoffCredits(t *testing.T, route string, oversized, giverOut, receiverOut bool) {
	var f *handoffFixture
	var giver *switchingProvider
	if route == "importedRewindSwitchAccount" {
		f = importedChat(t, harnessservice.ProviderCodex, "")
		f.audit = recoveryAudit{account: "A"}
		seedPostImportCheckpoint(t, f, "A", f.codex.id, "retained-cursor")
		f.timestamp++
		row := chat.Event{Type: "user", Provider: f.codex.id, AccountID: "A", Text: "discarded draft", T: f.timestamp}
		if _, err := f.store.AppendEvent(context.Background(), f.id, row); err != nil {
			t.Fatal(err)
		}
		if err := f.store.RewindBranch(context.Background(), f.id, f.timestamp); err != nil {
			t.Fatal(err)
		}
		giver = f.codex
	} else {
		f = newHandoffFixture(t)
		giver = f.claude
		if err := f.run(t, giver.id, "A", "previous accepted turn"); err != nil {
			t.Fatal(err)
		}
	}
	receiver := &receiverWithQuota{switchingProvider: f.codex, exhausted: receiverOut}
	registry := harnessservice.NewRegistry()
	for _, p := range []harnessservice.Provider{f.claude, receiver} {
		if err := registry.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	f.harnesses = registry
	f.compaction = runservice.NewCompaction(runservice.CompactionDependencies{Providers: registry, Windows: handoffWindow(8000)})

	giver.rejectDirect = true
	giver.directText = "retained latest facts"
	if oversized {
		giver.directText = strings.Repeat("x", 20000) + giver.directText
	}
	giver.summaryText = "small giver summary"
	if giverOut {
		giver.summaryErr = harnessservice.ErrCompactionQuota
	}
	receiverCompactions := 0
	receiver.probeIncoming = func(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		receiverCompactions++
		if req.AccountID != "B" || req.ResumeID != "" || req.Prompt != "" || !strings.Contains(req.HistoryPrefix, "retained latest facts") {
			t.Fatal("receiver compaction did not use the retained history in its own session")
		}
		if receiverOut {
			return emitQuotaFailure(emit)
		}
		emit(harnessservice.Event{Type: harnessservice.EventNativeContext, SessionID: "receiver-compacted", Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}

	err := f.run(t, receiver.id, "B", "continue exactly once")
	if len(giver.exports) == 0 {
		t.Fatal("the giver's retained history was never read")
	}
	giverCompactions := 0
	for _, export := range giver.exports {
		if export.AccountID != "A" || (route == "importedRewindSwitchAccount" && export.NativeCheckpoint != "retained-cursor") {
			t.Fatal("history was exported from the wrong account or checkpoint")
		}
		if export.ContextOperation == harnessservice.CompactContext {
			giverCompactions++
		}
	}
	wantGiver, wantReceiver := 0, 0
	if oversized {
		wantGiver = 1
		if giverOut {
			wantReceiver = 1
		}
	}
	if giverCompactions != wantGiver || receiverCompactions != wantReceiver {
		t.Fatalf("compactions (giver, receiver) = (%d, %d), want (%d, %d)", giverCompactions, receiverCompactions, wantGiver, wantReceiver)
	}
	if receiverOut && wantReceiver == 1 {
		if !errors.Is(err, harnessservice.ErrCompactionQuota) || receiver.turns != 0 {
			t.Fatalf("receiver compaction exhausted quota: err=%v, turns=%d", err, receiver.turns)
		}
		return
	}
	if receiver.turns != 1 {
		t.Fatalf("receiver got %d turn attempts, want one", receiver.turns)
	}
	if receiverOut {
		if !errors.Is(err, harnessservice.ErrRunFailed) {
			t.Fatalf("receiver quota error = %v", err)
		}
		return
	}
	if err != nil || len(receiver.requests) != 1 {
		t.Fatalf("funded receiver: err=%v, requests=%d", err, len(receiver.requests))
	}
	req := receiver.requests[0]
	content := req.HistoryPrefix + req.Prompt
	if req.AccountID != "B" || strings.Contains(content, "discarded draft") || strings.Count(content, "continue exactly once") != 1 {
		t.Fatal("receiver got the wrong history or user message")
	}
	if wantReceiver == 1 {
		if req.ResumeID != "receiver-compacted" {
			t.Fatal("receiver did not use its own compacted context")
		}
	} else {
		want := "retained latest facts"
		if oversized {
			want = "small giver summary"
		}
		if req.ResumeID != "" || !strings.Contains(content, want) {
			t.Fatal("fresh receiver is missing the giver's history")
		}
	}
}
