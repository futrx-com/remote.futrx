package tests

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
)

// capabilityFixedProvider reports the same catalog value on every probe, so
// a test can tell whether anything changed the metadata it shares.
type capabilityFixedProvider struct {
	id           service.ProviderID
	capabilities service.Capabilities
}

func (p *capabilityFixedProvider) ID() service.ProviderID { return p.id }

func (p *capabilityFixedProvider) Capabilities(context.Context, service.CapabilityRequest) (service.Capabilities, error) {
	return p.capabilities, nil
}

// capabilityCorruptNested changes every nested slice and raw message of the
// first catalog in place.
func capabilityCorruptNested(catalogs []service.Capabilities) {
	catalogs[0].ExecutionScopes[0] = "project"
	catalogs[0].Modes[0].Raw[0] = '['
	catalogs[0].Models[0].InputModalities[0] = "image"
	catalogs[0].Models[0].Raw[0] = '['
	catalogs[0].Models[0].UpgradeInfo[0] = '['
	catalogs[0].Models[0].AvailabilityNux[0] = '['
	catalogs[0].Models[0].ReasoningEfforts[0].Raw[0] = '['
	catalogs[0].Models[0].ServiceTiers[0].Raw[0] = '['
}

// TestCapabilityCloneCapabilitiesIsolatesNestedProviderMetadata checks, through
// List, that the catalogs a caller receives are deep copies: changing their
// nested metadata changes neither what the provider reported nor what the
// cache serves next, whether the catalogs came from discovery or the cache.
func TestCapabilityCloneCapabilitiesIsolatesNestedProviderMetadata(t *testing.T) {
	input := service.Capabilities{
		Provider:        "nested-agent",
		Source:          service.CapabilitySourceLive,
		ExecutionScopes: []string{"host"},
		Modes: []service.CapabilityOption{{
			Value: "default",
			Raw:   json.RawMessage(`{"mode":true}`),
		}},
		Models: []service.ModelCapability{{
			ID:              "model",
			InputModalities: []string{"text"},
			Raw:             json.RawMessage(`{"model":true}`),
			UpgradeInfo:     json.RawMessage(`{"upgrade":true}`),
			AvailabilityNux: json.RawMessage(`{"available":true}`),
			ReasoningEfforts: []service.CapabilityOption{{
				Value: "high",
				Raw:   json.RawMessage(`{"effort":true}`),
			}},
			ServiceTiers: []service.CapabilityOption{{
				Value: "priority",
				Raw:   json.RawMessage(`{"tier":true}`),
			}},
		}},
	}
	before, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	catalog := capability.New(
		capabilityCatalogTestRegistry{providers: []service.CapabilityProvider{
			&capabilityFixedProvider{id: "nested-agent", capabilities: input},
		}},
		nil,
		nil,
		capabilityTestSettings(),
	)

	discovered, err := catalog.List(context.Background(), capability.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(discovered)
	if err != nil {
		t.Fatal(err)
	}
	capabilityCorruptNested(discovered)

	after, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("clone mutated source metadata:\n before: %s\n  after: %s", before, after)
	}
	for _, source := range []string{"discovered", "cached"} {
		cached, err := catalog.List(context.Background(), capability.ListQuery{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(cached)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("changing %s catalogs mutated the cache:\n want: %s\n  got: %s", source, want, got)
		}
		capabilityCorruptNested(cached)
	}
}
