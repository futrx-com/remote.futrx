package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestServiceProviderIdentitySupportsFutureAgentsWithoutAcceptingUnsafeKeys(t *testing.T) {
	if got := service.NormalizeProviderID(" Future-Agent "); got != "future-agent" {
		t.Fatalf("normalized provider = %q", got)
	}
	for _, id := range []service.ProviderID{"claude", "future-agent", "agent2"} {
		if !service.ValidProviderID(id) {
			t.Fatalf("ValidProviderID(%q) = false", id)
		}
	}
	for _, id := range []service.ProviderID{"", "Future", "two words", "../agent", "-agent"} {
		if service.ValidProviderID(id) {
			t.Fatalf("ValidProviderID(%q) = true", id)
		}
	}
}
