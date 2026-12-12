package withcodex

import (
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// vendor is a catalog vendor with a Responses API endpoint, as its Codex
// harness sees it. Its ID also names its model provider in Codex.
type vendor struct {
	vendors.Vendor
}

// Vendors returns the catalog's vendors with a Responses API endpoint, in
// catalog order: one harness each. MiniMax's Codex harness is the minimax
// package.
func Vendors() []vendors.Vendor {
	var codex []vendors.Vendor
	for _, v := range vendors.Catalog() {
		if v.Responses != nil {
			codex = append(codex, v)
		}
	}
	return codex
}

// providerID returns the ID of the vendor's harness, which is also its
// model provider's name in Codex.
func (v vendor) providerID() service.ProviderID {
	return service.ProviderID(family + "-" + v.ID)
}

// harnessLabel returns the label of the vendor's harness, such as
// "DeepSeek (Codex)".
func (v vendor) harnessLabel() string {
	return v.Label + " (" + shortLabel + ")"
}

// homeDir returns the vendor harness's home relative to the user's home:
// a folder named after the vendor in the family's persistent folder.
func (v vendor) homeDir() string {
	return stateDir + "/" + v.ID
}

// home returns the harness's Codex home in a project container.
func (v vendor) home() string {
	return containerUserHome + "/" + v.homeDir()
}

// models returns the models offered at the vendor's Responses endpoint.
func (v vendor) models() []vendors.Model {
	return v.ResponsesModels()
}

// model returns the model a run asking for requested uses: that one when
// the vendor offers it, otherwise the vendor's first.
func (v vendor) model(requested string) vendors.Model {
	return vendors.Pick(v.models(), requested)
}

// catalog returns the vendor's models as Codex's runtime model catalog.
// They name no reasoning levels, so Codex leaves reasoning to the vendor.
func (v vendor) catalog() ([]byte, error) {
	offered := v.models()
	models := make([]codexharness.CatalogModel, len(offered))
	for index, model := range offered {
		models[index] = codexharness.CatalogModel{
			ID: model.ID, Description: v.Label, Images: model.Images,
			BaseInstructions: "You are a coding agent based on " + model.ID + ", running in Codex.",
		}
	}
	return codexharness.ModelCatalog(models)
}

// configArgs returns the Codex -c overrides that run model through the
// vendor's model provider: its context window, the runtime model catalog,
// and the vendor's Responses endpoint with the key from its variable.
func (v vendor) configArgs(model vendors.Model) []string {
	provider := string(v.providerID())
	return []string{
		"-c", `model="` + model.ID + `"`,
		"-c", `model_provider="` + provider + `"`,
		"-c", `model_context_window=` + strconv.Itoa(model.ContextWindow),
		"-c", `model_catalog_json="` + codexharness.CatalogPath(v.home()) + `"`,
		"-c", `model_providers.` + provider + `.name="` + v.Label + `"`,
		"-c", `model_providers.` + provider + `.base_url="` + v.Responses.BaseURL + `"`,
		"-c", `model_providers.` + provider + `.env_key="` + v.KeyVariable + `"`,
		"-c", `model_providers.` + provider + `.wire_api="` + wireAPI + `"`,
	}
}
