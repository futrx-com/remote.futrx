package withcodex

import (
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendorkey"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Vendor is a model vendor with an endpoint for OpenAI's Responses API,
// which Codex can use, and what Remote knows about it: where to get a key
// and how to check one, and its models.
type Vendor struct {
	// ID names the vendor in its harness's ID, "withcodex-<ID>", which is
	// also its model provider's name in Codex, and its home,
	// .withcodex/<ID>. Changing it is a data migration.
	ID string
	// Label names the vendor, as in "DeepSeek (Codex)".
	Label string
	// BaseURL is the vendor's Responses API base: Codex posts to
	// BaseURL/responses.
	BaseURL string
	// KeyVariable is the variable the key reaches Codex in.
	KeyVariable string
	// KeyLabel names the key, KeyURL is where users create one, and
	// KeyURLLabel is that link's label.
	KeyLabel    string
	KeyURL      string
	KeyURLLabel string
	// CheckKey asks the vendor whether it takes a key.
	CheckKey vendorkey.Check
	// Models are the models offered, the first by default.
	Models []Model
}

// Model is one of a vendor's models: its ID at the vendor, its label, its
// context window in tokens, and whether it takes images.
type Model struct {
	ID            string
	Label         string
	ContextWindow int
	Images        bool
}

// providerID returns the ID of the vendor's harness, which is also its
// model provider's name in Codex.
func (v Vendor) providerID() service.ProviderID {
	return service.ProviderID(family + "-" + v.ID)
}

// harnessLabel returns the label of the vendor's harness, such as
// "DeepSeek (Codex)".
func (v Vendor) harnessLabel() string {
	return v.Label + " (" + shortLabel + ")"
}

// homeDir returns the vendor harness's home relative to the user's home:
// a folder named after the vendor in the family's persistent folder.
func (v Vendor) homeDir() string {
	return stateDir + "/" + v.ID
}

// home returns the harness's Codex home in a project container.
func (v Vendor) home() string {
	return containerUserHome + "/" + v.homeDir()
}

// model returns the model a run asking for requested uses: that one when
// the vendor offers it, otherwise the vendor's first.
func (v Vendor) model(requested string) Model {
	for _, model := range v.Models {
		if model.ID == requested {
			return model
		}
	}
	if len(v.Models) == 0 {
		return Model{}
	}
	return v.Models[0]
}

// catalog returns the vendor's models as Codex's runtime model catalog.
// They name no reasoning levels, so Codex leaves reasoning to the vendor.
func (v Vendor) catalog() ([]byte, error) {
	models := make([]codexharness.CatalogModel, len(v.Models))
	for index, model := range v.Models {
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
func (v Vendor) configArgs(model Model) []string {
	provider := string(v.providerID())
	return []string{
		"-c", `model="` + model.ID + `"`,
		"-c", `model_provider="` + provider + `"`,
		"-c", `model_context_window=` + strconv.Itoa(model.ContextWindow),
		"-c", `model_catalog_json="` + codexharness.CatalogPath(v.home()) + `"`,
		"-c", `model_providers.` + provider + `.name="` + v.Label + `"`,
		"-c", `model_providers.` + provider + `.base_url="` + v.BaseURL + `"`,
		"-c", `model_providers.` + provider + `.env_key="` + v.KeyVariable + `"`,
		"-c", `model_providers.` + provider + `.wire_api="` + wireAPI + `"`,
	}
}

// capability returns the model as the platform lists it, from vendor.
func (m Model) capability(vendor string, first bool) service.ModelCapability {
	label := m.Label
	if label == "" {
		label = m.ID
	}
	modalities := []string{"text"}
	if m.Images {
		modalities = append(modalities, "image")
	}
	return service.ModelCapability{
		ID: m.ID, Label: label, Description: vendor, ContextWindowTokens: m.ContextWindow, ProviderDefault: first, InputModalities: modalities,
	}
}
