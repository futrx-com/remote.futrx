package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// kimiCapabilities runs Capabilities on the host against a fake kimi whose
// `provider list --json` prints catalog and whose `provider list` prints
// defaults.
func kimiCapabilities(t *testing.T, catalog, defaults string) (service.Capabilities, error) {
	t.Helper()
	bin := kimiFakeBin(t)
	catalogFile, defaultsFile := filepath.Join(bin, "catalog.json"), filepath.Join(bin, "defaults.txt")
	if err := os.WriteFile(catalogFile, []byte(catalog), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(defaultsFile, []byte(defaults), 0o600); err != nil {
		t.Fatal(err)
	}
	kimiWriteScript(t, bin, "kimi", `[ "$1 $2" = "provider list" ] || exit 9
if [ "$3" = --json ]; then cat `+kimiShellQuote(t, catalogFile)+`; else cat `+kimiShellQuote(t, defaultsFile)+`; fi
`)
	return kimiNewProvider(t, module.BuildDependencies{}).Capabilities(context.Background(), service.CapabilityRequest{})
}

func TestKimiParseCapabilitiesFromProviderJSON(t *testing.T) {
	caps, err := kimiCapabilities(t, `{
  "providers": {"custom": {"defaultModel": "fast"}},
  "models": {
    "moonshot/kimi-k2": {
      "provider": "custom",
      "model": "kimi-k2-0711-preview",
      "displayName": "Kimi K2 0711 Preview"
    },
    "fast": {
      "provider": "custom",
      "model": "kimi-k2.5",
      "max_context_size": 32768, "overrides":{"maxContextSize":24576},
      "displayName": "Kimi K2.5",
      "supportEfforts": ["low", "medium", "high"],
      "defaultEffort": "medium"
    }
  }
}`, "Default model: fast")
	if err != nil {
		t.Fatal(err)
	}
	if len(caps.Models) != 3 || caps.Models[1].ID != "fast" || caps.Models[2].ID != "moonshot/kimi-k2" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if caps.Models[0].ContextWindowTokens != 24576 || caps.Models[1].ContextWindowTokens != 24576 {
		t.Fatal("model context override lost")
	}
	if caps.Models[1].Label != "Kimi K2.5" || !caps.Models[1].ProviderDefault {
		t.Fatalf("fast model = %+v", caps.Models[1])
	}
	if got := caps.Models[1].ReasoningEfforts; len(got) != 4 || got[3].Value != "high" || caps.Models[1].DefaultReasoningEffort != "medium" {
		t.Fatalf("reasoning efforts = %+v", got)
	}
	if caps.Models[2].Label != "Kimi K2 0711 Preview" || caps.Models[2].Description != "Provider model: kimi-k2-0711-preview" {
		t.Fatalf("versioned model = %+v", caps.Models[2])
	}
	if len(caps.Modes) != 1 || caps.Modes[0].Value != string(service.RunModeDefault) {
		t.Fatalf("modes = %+v", caps.Modes)
	}
}

func TestKimiParseCapabilitiesAllowsEmptyBuiltInCatalog(t *testing.T) {
	caps, err := kimiCapabilities(t, `{"providers":{},"models":{}}`, "")
	if err != nil || len(caps.Models) != 1 || caps.Models[0].ID != "" {
		t.Fatalf("capabilities = %+v, err = %v", caps, err)
	}
}

// The default model is read from the "Default model:" line of the plain
// `kimi provider list` output, and wins over the catalog's own default.
func TestKimiParseDefaultModel(t *testing.T) {
	caps, err := kimiCapabilities(t, `{
  "default_model": "other",
  "models": {"moonshot/kimi-k2": {"model": "kimi-k2"}, "other": {"model": "other"}}
}`, "custom type=anthropic models=2\n\nDefault model: moonshot/kimi-k2\n")
	if err != nil {
		t.Fatal(err)
	}
	var defaults []string
	for _, model := range caps.Models {
		if model.ID != "" && model.ProviderDefault {
			defaults = append(defaults, model.ID)
		}
	}
	if len(defaults) != 1 || defaults[0] != "moonshot/kimi-k2" {
		t.Fatalf("default models = %q", defaults)
	}
}

func TestKimiModelOverridesCanRemoveBaseEfforts(t *testing.T) {
	caps, err := kimiCapabilities(t, `{
  "models": {
    "exact-alias": {
      "provider": "custom",
      "model": "provider/exact-model-v2",
      "displayName": "Base Model",
      "supportEfforts": ["low", "high"],
      "defaultEffort": "high",
      "overrides": {"displayName": "Exact Model V2", "supportEfforts": []}
    }
  }
}`, "Default model: exact-alias")
	if err != nil {
		t.Fatal(err)
	}
	// Every catalog starts with the Auto entry for the provider's own choice.
	if len(caps.Models) == 0 || caps.Models[0].ID != "" {
		t.Fatalf("models = %+v, want Auto first", caps.Models)
	}
	models := caps.Models[1:]
	if len(models) != 1 || models[0].Label != "Exact Model V2" || len(models[0].ReasoningEfforts) != 0 || models[0].DefaultReasoningEffort != "" {
		t.Fatalf("model = %+v", models)
	}
}
