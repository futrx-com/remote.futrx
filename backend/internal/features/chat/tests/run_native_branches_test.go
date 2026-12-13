package tests

import (
	"context"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func forkHandoffFixture(t *testing.T, f *handoffFixture) chat.ID {
	t.Helper()
	source := f.id
	_, err := f.store.ForkChat(context.Background(), source, chat.Meta{
		ID: "fedcba654321", Provider: harnessservice.ProviderClaude, Cwd: t.TempDir(),
	}, -1)
	if err != nil {
		t.Fatal(err)
	}
	f.id = "fedcba654321"
	return source
}

func TestNativeRewindUsesRetainedCheckpointAndMissingHarnessHistory(t *testing.T) {
	f := newHandoffFixture(t)
	f.claude.nativeCheckpoints = true
	f.codex.nativeCheckpoints = true
	for _, step := range []struct {
		provider harnessservice.ProviderID
		text     string
	}{{harnessservice.ProviderClaude, "retained Claude turn"}, {harnessservice.ProviderCodex, "retained Codex turn"}, {harnessservice.ProviderClaude, "discarded Claude turn"}} {
		if err := f.run(t, step.provider, "account-a", step.text); err != nil {
			t.Fatal(err)
		}
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	var before int64
	for _, event := range events {
		if event.Type == "user" && event.Text == "discarded Claude turn" {
			before = event.T
		}
	}
	if err = f.store.RewindBranch(context.Background(), f.id, before); err != nil {
		t.Fatal(err)
	}
	if err = f.run(t, harnessservice.ProviderClaude, "account-a", "replacement turn"); err != nil {
		t.Fatal(err)
	}
	req := f.claude.requests[2]
	if !req.Fork || req.NativeCheckpoint != "claude-turn-1" || req.ResumeID != "claude-native-1" || req.NativeConversationID != string(f.id) {
		t.Fatalf("wrong native rewind: %+v", req)
	}
	if strings.Contains(req.Prompt, "retained Claude turn") || strings.Contains(req.Prompt, "discarded Claude turn") || !strings.Contains(req.Prompt, "codex native history") || f.codex.exports[len(f.codex.exports)-1].NativeCheckpoint != "codex-turn-1" || strings.Count(req.Prompt, "replacement turn") != 1 {
		t.Fatalf("wrong suffix: %s", req.Prompt)
	}
	if err = f.run(t, harnessservice.ProviderClaude, "account-a", "continue branch"); err != nil {
		t.Fatal(err)
	}
	resumed := f.claude.requests[3]
	if resumed.Fork || resumed.NativeCheckpoint != "" || resumed.ResumeID != "claude-native-2" || strings.Contains(resumed.Prompt, "retained Codex turn") {
		t.Fatalf("new native branch was not resumed: %+v", resumed)
	}
}

func TestNativeForkKeepsCapturedBoundaryAndSourceAccountHome(t *testing.T) {
	f := newHandoffFixture(t)
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "shared prefix"); err != nil {
		t.Fatal(err)
	}
	source := forkHandoffFixture(t, f)
	target := f.id
	f.id = source
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "source future"); err != nil {
		t.Fatal(err)
	}
	f.id = target
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "fork request"); err != nil {
		t.Fatal(err)
	}
	req := f.claude.requests[2]
	if !req.Fork || req.NativeCheckpoint != "claude-turn-1" || req.ResumeID != "claude-native-1" || req.ConversationID != string(target) || req.NativeConversationID != string(source) {
		t.Fatalf("wrong captured branch: %+v", req)
	}
	if strings.Contains(req.Prompt, "shared prefix") || strings.Contains(req.Prompt, "source future") {
		t.Fatal(req.Prompt)
	}
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "fork continuation"); err != nil {
		t.Fatal(err)
	}
	req = f.claude.requests[3]
	if req.ResumeID != "claude-native-2" || req.Fork || req.NativeConversationID != string(source) {
		t.Fatalf("native fork home lost: %+v", req)
	}
	f.id = source
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "source continuation"); err != nil {
		t.Fatal(err)
	}
	if req = f.claude.requests[4]; req.ResumeID != "claude-native-1" || req.Fork {
		t.Fatalf("source mapping changed: %+v", req)
	}
}

func TestNativeForkUnavailableReconstructsOnceWithAllRetainedHistory(t *testing.T) {
	f := newHandoffFixture(t)
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "retained prefix"); err != nil {
		t.Fatal(err)
	}
	forkHandoffFixture(t, f)
	f.claude.unavailableCheckpoint = true
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "current question"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.requests) != 3 {
		t.Fatalf("attempts=%d", len(f.claude.requests))
	}
	failed, retry := f.claude.requests[1], f.claude.requests[2]
	if !failed.Fork || failed.NativeCheckpoint == "" {
		t.Fatal("did not try native fork")
	}
	if retry.Fork || retry.ResumeID != "" || retry.NativeCheckpoint != "" || retry.NativeConversationID != "" {
		t.Fatalf("native options survived recovery: %+v", retry)
	}
	if !strings.Contains(retry.Prompt, "retained prefix") || strings.Count(retry.Prompt, "current question") != 1 {
		t.Fatal(retry.Prompt)
	}
	if err := f.run(t, harnessservice.ProviderClaude, "account-a", "continue fresh session"); err != nil {
		t.Fatal(err)
	}
	if req := f.claude.requests[3]; req.NativeConversationID != string(f.id) || req.Fork || req.ResumeID != "claude-native-2" {
		t.Fatalf("fresh home was not persisted: %+v", req)
	}
}

func TestInterruptedCodexRecoversWithoutReplayingOversizedHistory(t *testing.T) {
	f := newHandoffFixture(t)
	f.codex.nativeCheckpoints = true
	// The first prompt fits on its own. Replaying it inside a history envelope exceeds the limit.
	if err := f.run(t, harnessservice.ProviderCodex, "account-a", strings.Repeat(".", 1<<20)); err != nil {
		t.Fatal(err)
	}
	f.codex.interrupt = true
	if err := f.run(t, harnessservice.ProviderCodex, "account-a", "interrupted request"); err != nil {
		t.Fatal(err)
	}
	f.codex.interrupt = false
	if err := f.run(t, harnessservice.ProviderCodex, "account-a", "continue work"); err != nil {
		t.Fatal(err)
	}
	req := f.codex.requests[2]
	if !req.Fork || req.ResumeID != "codex-native-1" || req.NativeCheckpoint != "codex-turn-1" {
		t.Fatal("retry did not fork the last completed Codex turn")
	}
	if !strings.Contains(req.Prompt, "interrupted request") || !strings.Contains(req.Prompt, "codex tests passed") || strings.Count(req.Prompt, "continue work") != 1 {
		t.Fatal("retry lost the interrupted turn or duplicated the new request")
	}
}

func TestNativeRecoveryNeverRetriesAcceptedInput(t *testing.T) {
	for _, recoveryError := range []error{harnessservice.ErrNativeCheckpointUnavailable, harnessservice.ErrSessionNotFound} {
		t.Run(recoveryError.Error(), func(t *testing.T) {
			f := newHandoffFixture(t)
			f.claude.nativeCheckpoints = true
			if err := f.run(t, harnessservice.ProviderClaude, "", "retained prefix"); err != nil {
				t.Fatal(err)
			}
			forkHandoffFixture(t, f)
			f.claude.errorAfterInput = recoveryError
			if err := f.run(t, harnessservice.ProviderClaude, "", "accepted request"); err == nil {
				t.Fatal("expected failure")
			}
			if len(f.claude.requests) != 2 {
				t.Fatal("accepted input was retried")
			}
			f.claude.errorAfterInput = nil
			if err := f.run(t, harnessservice.ProviderClaude, "", "user retry"); err != nil {
				t.Fatal(err)
			}
			if req := f.claude.requests[2]; !req.Fork || req.ResumeID != "claude-native-1" || req.NativeCheckpoint != "claude-turn-1" || !strings.Contains(req.Prompt, "accepted request") {
				t.Fatalf("user retry did not fork the last completed turn: %+v", req)
			}
		})
	}
}

func TestNativeForkRequiresNewSessionIdentity(t *testing.T) {
	f := newHandoffFixture(t)
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harnessservice.ProviderClaude, "", "retained prefix"); err != nil {
		t.Fatal(err)
	}
	forkHandoffFixture(t, f)
	f.claude.reuseForkSession = true
	if err := f.run(t, harnessservice.ProviderClaude, "", "branch request"); err == nil || !strings.Contains(err.Error(), "new session") {
		t.Fatalf("fork reused source: %v", err)
	}
	if len(f.claude.requests) != 2 {
		t.Fatal("invalid native fork retried")
	}
}
