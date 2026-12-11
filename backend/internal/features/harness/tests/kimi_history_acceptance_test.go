package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Kimi accepted the input once it replied and named the session it saved.
func TestKimiInputAcceptanceRequiresOutputAndResumeHint(t *testing.T) {
	for _, withOutput := range []bool{false, true} {
		lines := []string{`{"role":"meta","type":"session.resume_hint","session_id":"native"}`}
		if withOutput {
			lines = append([]string{`{"role":"assistant","content":"done"}`}, lines...)
		}
		accepted := false
		for _, event := range kimiDecode(t, service.RunRequest{TrackInputAcceptance: true}, lines...) {
			if event.Kind == adapter.EventContent && event.Content.Type == service.EventInputAccepted {
				accepted = true
				if event.Content.SessionID != "native" || event.Content.Status != "kimi_assistant_and_resume_hint" {
					t.Fatal(event.Content)
				}
			}
		}
		if accepted != withOutput {
			t.Fatalf("withOutput=%v accepted=%v", withOutput, accepted)
		}
	}
}
