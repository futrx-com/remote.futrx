package harness

import (
	"encoding/json"
	"strings"
)

// ProviderID is the stable identifier of a harness provider, such as claude
// or codex. It keys the provider registry, labels the events a provider
// emits, and is what other features store to name a harness.
type ProviderID string

// NativeEnvelope retains provider-owned protocol data without forcing it
// through the provider-neutral event vocabulary. Payload contains the native
// notification params, not binary attachments or client response secrets.
type NativeEnvelope struct {
	SchemaVersion int             `json:"schemaVersion"`
	Method        string          `json:"method"`
	ThreadID      string          `json:"threadId,omitempty"`
	TurnID        string          `json:"turnId,omitempty"`
	ItemID        string          `json:"itemId,omitempty"`
	RequestID     string          `json:"requestId,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
}

// NormalizeProviderID canonicalizes a provider identifier without assuming it
// belongs to Remote's current built-in set. Catalog membership is a separate
// application-level decision.
func NormalizeProviderID(value string) ProviderID {
	return ProviderID(strings.ToLower(strings.TrimSpace(value)))
}

// ValidProviderID accepts stable lowercase identifiers suitable for API keys,
// map keys, route segments, and persisted session ownership.
func ValidProviderID(id ProviderID) bool {
	value := string(id)
	if value == "" || value[0] < 'a' || value[0] > 'z' {
		return false
	}
	for index := 1; index < len(value); index++ {
		char := value[index]
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' {
			continue
		}
		return false
	}
	return true
}
