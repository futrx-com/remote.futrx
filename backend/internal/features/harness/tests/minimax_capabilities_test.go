package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestMinimaxCapabilitiesExposeDiscoveredMiniMaxModels(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = "sk-cp-key"
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"},{"id":"MiniMax-M2.7"},{"id":"MiniMax-M2.5-highspeed"}]}`))
	caps, err := env.provider().Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Provider != service.ProviderMiniMax || caps.DefaultMode != service.RunModeDefault ||
		caps.Source != service.CapabilitySourceLive {
		t.Fatalf("capabilities = %#v", caps)
	}
	if len(caps.Models) != 4 || caps.Models[0].ID != "" || caps.Models[1].ID != "MiniMax-M3" ||
		caps.Models[2].ID != "MiniMax-M2.7" || caps.Models[3].ID != "MiniMax-M2.5-highspeed" {
		t.Fatalf("models = %#v", caps.Models)
	}
	if !caps.Models[1].ProviderDefault || caps.Models[2].ProviderDefault {
		t.Fatalf("provider defaults = %#v", caps.Models)
	}
	if caps.Models[1].DefaultReasoningEffort != "high" || len(caps.Models[1].ReasoningEfforts) != 3 ||
		caps.Models[1].ReasoningEfforts[1].Value != "none" || caps.Models[1].ReasoningEfforts[2].Value != "high" {
		t.Fatalf("M3 reasoning = %#v", caps.Models[1])
	}
	if caps.Models[2].DefaultReasoningEffort != "high" || len(caps.Models[2].ReasoningEfforts) != 0 {
		t.Fatalf("M2.7 reasoning = %#v", caps.Models[2])
	}
	if len(caps.Modes) != 2 || caps.Modes[1].Value != string(service.RunModePlan) {
		t.Fatalf("modes = %#v", caps.Modes)
	}
}

func TestMinimaxCapabilitiesReturnUnpinnedFallbackWhenDiscoveryFails(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = "sk-cp-key"
	env.api.serveModels(minimaxRespond(http.StatusInternalServerError, `{}`))
	caps, err := env.provider().Capabilities(context.Background(), service.CapabilityRequest{})
	if !errors.Is(err, minimax.ErrMiniMaxModelDiscoveryUnavailable) {
		t.Fatalf("error = %v", err)
	}
	if caps.Source != service.CapabilitySourceFallback || len(caps.Models) != 1 || caps.Models[0].ID != "" {
		t.Fatalf("fallback = %#v", caps)
	}
}

func TestMinimaxMiniMaxReasoningEffortUsesPerModelSupport(t *testing.T) {
	tests := []struct {
		model string
		input service.ReasoningEffort
		want  string
	}{
		{model: "MiniMax-M3", input: "", want: "high"},
		{model: "MiniMax-M3", input: "none", want: "none"},
		{model: "MiniMax-M3-highspeed", input: "NONE", want: "none"},
		{model: "MiniMax-M3", input: "medium", want: "high"},
		{model: "MiniMax-M2.7", input: "none", want: "high"},
	}
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"},{"id":"MiniMax-M3-highspeed"},{"id":"MiniMax-M2.7"}]}`))
	for _, test := range tests {
		req := service.RunRequest{ProjectID: "project", Model: test.model, Preferences: service.RunPreferences{ReasoningEffort: test.input}}
		if _, err := env.run(context.Background(), req, nil); err != nil {
			t.Fatal(err)
		}
		var turn struct {
			Effort string `json:"effort"`
		}
		sent := env.sent("turn/start")
		if len(sent) != 1 || json.Unmarshal(sent[0], &turn) != nil {
			t.Fatalf("turn/start = %s", sent)
		}
		if turn.Effort != test.want {
			t.Fatalf("effort of %q at %q = %q, want %q", test.model, test.input, turn.Effort, test.want)
		}
	}
}
