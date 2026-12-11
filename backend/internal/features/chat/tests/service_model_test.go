package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"encoding/json"
	"testing"
)

func TestCapabilityValuesRemainProviderDefined(t *testing.T) {
	if got := service.NormalizeReasoningEffort(" Future.V2 "); got != "Future.V2" {
		t.Fatalf("reasoning effort = %q", got)
	}
	if got := service.NormalizeServiceTier(" Burst_2 "); got != "Burst_2" {
		t.Fatalf("service tier = %q", got)
	}
	if got := service.NormalizeServiceTier("unsafe;value"); got != "" {
		t.Fatalf("unsafe service tier = %q", got)
	}
}

func TestNormalizeProviderKeepsFutureSafeIdentifiers(t *testing.T) {
	if got := service.NormalizeProvider(" Future-Agent "); got != "future-agent" {
		t.Fatalf("future provider = %q", got)
	}
	if got := service.NormalizeProvider("unsafe provider"); got != chat.ProviderCodex {
		t.Fatalf("unsafe provider fallback = %q, want codex", got)
	}
}

func TestNormalizeExecutionPoliciesPreservesKnownValuesAndDefaultsUnknownValues(t *testing.T) {
	if got := service.NormalizeApprovalPolicy(" never "); got != "never" {
		t.Fatalf("approval policy = %q, want never", got)
	}
	if got := service.NormalizeApprovalPolicy("unknown"); got != "on-request" {
		t.Fatalf("approval policy fallback = %q, want on-request", got)
	}
	if got := service.NormalizeSandboxPolicy(" readOnly "); got != "readOnly" {
		t.Fatalf("sandbox policy = %q, want readOnly", got)
	}
	if got := service.NormalizeSandboxPolicy("unknown"); got != "workspaceWrite" {
		t.Fatalf("sandbox policy fallback = %q, want workspaceWrite", got)
	}
}

func TestMetaJSONPreservesExplicitAutoSelections(t *testing.T) {
	raw, err := json.Marshal(service.Meta{ID: "abcd"})
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"model", "mode", "reasoningEffort", "serviceTier"} {
		value, ok := result[field]
		if !ok || value != "" {
			t.Fatalf("%s = %#v, present = %t", field, value, ok)
		}
	}
}

func TestMetaSessionsImportAndMirrorLegacyFields(t *testing.T) {
	meta := service.Meta{
		ClaudeSessionID:      "claude-session",
		AntigravitySessionID: "agy-session",
	}
	meta.NormalizeSessions()
	if meta.SessionID(chat.ProviderClaude) != "claude-session" || meta.SessionID(chat.ProviderAntigravity) != "agy-session" {
		t.Fatalf("imported sessions = %#v", meta.Sessions)
	}

	meta.SetSessionID("future-agent", "future-session")
	meta.SetSessionID(chat.ProviderClaude, "updated-claude")
	if meta.Sessions["future-agent"] != "future-session" || meta.ClaudeSessionID != "updated-claude" {
		t.Fatalf("updated sessions = %#v, legacy Claude = %q", meta.Sessions, meta.ClaudeSessionID)
	}

	snapshot := meta.SessionSnapshot()
	snapshot[chat.ProviderClaude] = "mutated"
	if meta.SessionID(chat.ProviderClaude) != "updated-claude" {
		t.Fatal("session snapshot mutated the metadata")
	}
}

func TestEventSessionSupportsFutureProvidersAndLegacyFields(t *testing.T) {
	event := service.Event{Type: "session"}
	event.SetSession("future-agent", "future-session")
	if event.Provider != "future-agent" || event.SessionID != "future-session" {
		t.Fatalf("generic session event = %#v", event)
	}

	legacy := service.Event{Type: "session", KimiSessionID: "kimi-session"}
	legacy.NormalizeSession()
	if legacy.Provider != chat.ProviderKimi || legacy.SessionID != "kimi-session" || legacy.KimiSessionID != "kimi-session" {
		t.Fatalf("normalized legacy event = %#v", legacy)
	}
}
