package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestClaudeInputAcceptanceRequiresNativeAssistantMessage(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{TrackInputAcceptance: true})
	for _, event := range claudeContents(decoder.decode(`{"type":"system","subtype":"init","session_id":"native-session"}`)) {
		if event.Type == service.EventInputAccepted {
			t.Fatal("session initialization is not input acceptance")
		}
	}
	accepted := 0
	for _, event := range claudeContents(decoder.decode(`{"type":"assistant","session_id":"native-session","uuid":"native-message","message":{"id":"api-id","role":"assistant","content":[{"type":"tool_use","id":"tool-1","name":"read","input":{"path":"x"}}]}}`)) {
		if event.MessageID != "native-message" {
			t.Fatalf("lost native UUID: %#v", event)
		}
		if event.Native == nil || event.Native.ItemID != "native-message" {
			t.Fatalf("lost native envelope: %#v", event)
		}
		if event.Type == service.EventInputAccepted {
			accepted++
			if event.SessionID != "native-session" || event.Status == "" {
				t.Fatal(event)
			}
		}
	}
	if accepted != 1 {
		t.Fatalf("acceptance events=%d", accepted)
	}
}

// Only the CLI's own "no such session" error makes a resume report
// service.ErrSessionNotFound, which lets the caller start a new native
// session; any other failure must not.
func TestClaudeMissingSessionRecoveryDoesNotMatchOtherErrors(t *testing.T) {
	for _, test := range []struct {
		message string
		want    bool
	}{
		{"No conversation found with session ID: native-session", true},
		{"Session not found on upstream server", false},
		{"No conversation found with session ID: other-session", false},
		{"Authentication failed", false},
	} {
		claudeInstallFakeClaude(t, `printf '%s\n' "$FAKE_CLAUDE_ERROR" >&2; exit 1`)
		t.Setenv("FAKE_CLAUDE_ERROR", test.message)
		provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
		err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), ResumeID: "native-session", Prompt: "hello"}, nil)
		if err == nil {
			t.Fatalf("%q: run succeeded", test.message)
		}
		if got := errors.Is(err, service.ErrSessionNotFound); got != test.want {
			t.Errorf("%q: %v", test.message, got)
		}
	}
}

func TestClaudeStreamDeltaIdentityUsesMessageNotPerEventUUID(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{TrackInputAcceptance: true, ResumeID: "session"})
	decoder.decode(`{"type":"stream_event","uuid":"start-event","event":{"type":"message_start","message":{"id":"stable-message"}}}`)
	for _, uuid := range []string{"first-delta", "second-delta"} {
		events := claudeContents(decoder.decode(`{"type":"stream_event","uuid":"` + uuid + `","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"fragment"}}}`))
		if len(events) != 1 || events[0].MessageID != "stable-message" || events[0].Native == nil || events[0].Native.ItemID != uuid {
			t.Fatalf("identity lost: %#v", events)
		}
	}
}
