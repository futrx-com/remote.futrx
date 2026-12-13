package tests

import (
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// TestVendorCatalogIsUsable checks every vendor in the catalog: a unique
// ID harness IDs can carry; a key label, a key page, and a key check; at
// least one endpoint, each on HTTPS with models whose IDs the platform
// takes and whose windows are known; and, for a Responses endpoint, a key
// variable of its own that Codex harnesses do not remove.
func TestVendorCatalogIsUsable(t *testing.T) {
	idPattern := regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	variablePattern := regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	ids, variables := map[string]bool{}, map[string]bool{}
	https := func(raw string) bool {
		parsed, err := url.Parse(raw)
		return err == nil && parsed.Scheme == "https" && parsed.Host != ""
	}
	checkModels := func(id, endpoint string, models []vendors.Model) {
		if len(models) == 0 {
			t.Fatalf("%s: the %s endpoint offers no models", id, endpoint)
		}
		seen := map[string]bool{}
		for _, model := range models {
			if service.NormalizeModelID(model.ID) != model.ID || model.ID == "" || seen[model.ID] || model.ContextWindow <= 0 {
				t.Fatalf("%s: %s model %+v", id, endpoint, model)
			}
			seen[model.ID] = true
		}
	}
	for _, vendor := range vendors.Catalog() {
		if !idPattern.MatchString(vendor.ID) || ids[vendor.ID] {
			t.Fatalf("vendor ID %q is malformed or repeated", vendor.ID)
		}
		ids[vendor.ID] = true
		if vendor.Label == "" || vendor.KeyLabel == "" || vendor.KeyURLLabel == "" || !https(vendor.KeyURL) || vendor.CheckKey == nil {
			t.Fatalf("%s: key = %q %q %q, check %v", vendor.ID, vendor.KeyLabel, vendor.KeyURL, vendor.KeyURLLabel, vendor.CheckKey != nil)
		}
		if vendor.Anthropic == nil && vendor.Responses == nil {
			t.Fatalf("%s has no endpoint", vendor.ID)
		}
		if anthropic := vendor.Anthropic; anthropic != nil {
			if !https(anthropic.BaseURL) || service.NormalizeModelID(anthropic.FastModel) != anthropic.FastModel {
				t.Fatalf("%s: Anthropic endpoint %+v", vendor.ID, anthropic)
			}
			for _, entry := range anthropic.Env {
				if name, _, ok := strings.Cut(entry, "="); !ok || !variablePattern.MatchString(name) {
					t.Fatalf("%s: variable %q", vendor.ID, entry)
				}
			}
			checkModels(vendor.ID, "Anthropic", vendor.AnthropicModels())
		}
		if responses := vendor.Responses; responses != nil {
			if !https(responses.BaseURL) || strings.HasSuffix(responses.BaseURL, "/responses") {
				t.Fatalf("%s: Responses endpoint %+v", vendor.ID, responses)
			}
			if !variablePattern.MatchString(vendor.KeyVariable) || variables[vendor.KeyVariable] || vendor.KeyVariable == "OPENAI_API_KEY" {
				t.Fatalf("%s: key variable %q is malformed, repeated, or removed", vendor.ID, vendor.KeyVariable)
			}
			variables[vendor.KeyVariable] = true
			checkModels(vendor.ID, "Responses", vendor.ResponsesModels())
		}
	}
}
