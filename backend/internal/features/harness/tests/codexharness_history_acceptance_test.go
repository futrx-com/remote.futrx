package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestCodexharnessTurnStartResponseCarriesAcceptanceEvidence(t *testing.T) {
	server := codexharnessNewAppServer(t).thread("native-thread", "gpt-test").
		reply("turn/start", `{"id":3,"result":{"turn":{"id":"native-turn"}}}`, codexharnessTurnCompleted)
	events, err := server.run(t, service.RunRequest{Provider: service.ProviderCodex, TrackInputAcceptance: true, Prompt: "work"}, "Codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	accepted := codexharnessEventsOfType(events, service.EventInputAccepted)
	if len(accepted) != 1 {
		t.Fatalf("events=%#v", events)
	}
	if accepted[0].SessionID != "native-thread" || accepted[0].Native == nil || accepted[0].Native.TurnID != "native-turn" {
		t.Fatalf("missing correlation=%#v", accepted[0])
	}
}
