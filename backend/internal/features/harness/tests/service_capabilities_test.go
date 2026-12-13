package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestServiceNormalizeCapabilityValue(t *testing.T) {
	for input, want := range map[string]string{
		" xhigh ":   "xhigh",
		"priority":  "priority",
		"future.v2": "future.v2",
		"bad value": "",
		"bad;value": "",
	} {
		if got := service.NormalizeCapabilityValue(input); got != want {
			t.Fatalf("NormalizeCapabilityValue(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestServicePreferenceValueGrammarPreservesStoredSelections(t *testing.T) {
	for input, want := range map[string]string{
		" Future.V2 ": "Future.V2",
		"Burst_2":     "Burst_2",
		"":            "",
		"bad value":   "",
		"future-速":    "",
	} {
		if got := service.NormalizePreferenceValue(input); got != want {
			t.Fatalf("NormalizePreferenceValue(%q) = %q, want %q", input, got, want)
		}
	}
	if !service.ValidPreferenceValue(" Auto.V2 ") || !service.ValidPreferenceValue("") {
		t.Fatal("expected trimmed and Auto preference values to remain valid")
	}
	if service.ValidPreferenceValue("bad value") || service.ValidPreferenceValue("future-速") {
		t.Fatal("expected unsafe preference values to remain invalid")
	}
}

func TestServiceNormalizeModelIDAllowsNamespacedModels(t *testing.T) {
	for input, want := range map[string]string{
		" openai/gpt-5 ": "openai/gpt-5",
		"provider:model": "provider:model",
		"bad model":      "",
	} {
		if got := service.NormalizeModelID(input); got != want {
			t.Fatalf("NormalizeModelID(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestServiceWithAutoModelUsesProviderDefaultControls(t *testing.T) {
	models := []service.ModelCapability{
		{ID: "fast", ReasoningEfforts: []service.CapabilityOption{{Value: "low", Label: "Low"}}},
		{
			ID: "default", ProviderDefault: true,
			ReasoningEfforts: []service.CapabilityOption{{Value: "high", Label: "High"}},
			ServiceTiers:     []service.CapabilityOption{{Value: "priority", Label: "Fast"}},
		},
	}
	got := service.WithAutoModel(models, "provider default")
	if len(got) != 3 || got[0].ID != "" || got[0].ReasoningEfforts[0].Value != "high" || got[0].ServiceTiers[0].Value != "priority" {
		t.Fatalf("unexpected auto model: %+v", got[0])
	}
}
