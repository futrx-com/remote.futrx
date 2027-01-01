// Package vendors is the catalog of model vendors whose models users run
// with their own API key in Claude Code, through an Anthropic-compatible
// endpoint, or in Codex, through a Responses API endpoint: where to get a
// key and how to check one, each endpoint, and the models offered there.
// The withclaude and withcodex packages build one harness per vendor and
// endpoint.
package vendors

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Vendor is one model vendor and what Remote knows about it.
type Vendor struct {
	// ID names the vendor in its harnesses' IDs, such as
	// "withclaude-<ID>", and their homes. Changing it is a data migration.
	ID string
	// Label names the vendor, as in "MiniMax (Claude)".
	Label string
	// KeyLabel names the key, KeyURL is where users create one, and
	// KeyURLLabel is that link's label.
	KeyLabel    string
	KeyURL      string
	KeyURLLabel string
	// KeyVariable is the variable Codex reads the key from.
	KeyVariable string
	// CheckKey asks the vendor whether it takes a key.
	CheckKey Check
	// Models are the models offered at every endpoint that names none of
	// its own, the first by default.
	Models []Model
	// Anthropic is the vendor's Anthropic-compatible endpoint, which
	// Claude Code uses, or nil.
	Anthropic *Anthropic
	// Responses is the vendor's Responses API endpoint, which Codex uses,
	// or nil.
	Responses *Responses
	// Quota reads the plan limits of a key, or is nil when Remote reads
	// none for the vendor.
	Quota func(ctx context.Context, key string) ([]service.Quota, error)
	// LimitResetGuide says where users use the limit resets the vendor gives
	// its plans, or is nil when it gives none.
	LimitResetGuide *adapter.LimitResetGuide
}

// Anthropic is a vendor's Anthropic-compatible endpoint: its base URL, the
// models offered there when they differ from the vendor's, the model for
// Claude Code's background tasks, and more variables the vendor's guide to
// Claude Code asks for.
type Anthropic struct {
	BaseURL string
	Models  []Model
	// List reads the models offered at the endpoint from the vendor, or is
	// nil when Remote offers only Models. Models are offered while there is
	// no key or no answer, and the first of them stays the default when
	// List offers it too.
	List      ModelList
	FastModel string
	Env       []string
}

// Responses is a vendor's Responses API endpoint: its base URL, to which
// Codex posts BaseURL/responses, and the models offered there when they
// differ from the vendor's.
type Responses struct {
	BaseURL string
	Models  []Model
}

// Model is one of a vendor's models: its ID at the vendor, its label, its
// context window in tokens, and whether it takes images.
type Model struct {
	ID            string
	Label         string
	ContextWindow int
	Images        bool
}

// AnthropicModels returns the models offered at the vendor's
// Anthropic-compatible endpoint.
func (v Vendor) AnthropicModels() []Model {
	if v.Anthropic != nil && len(v.Anthropic.Models) > 0 {
		return v.Anthropic.Models
	}
	return v.Models
}

// ResponsesModels returns the models offered at the vendor's Responses
// API endpoint.
func (v Vendor) ResponsesModels() []Model {
	if v.Responses != nil && len(v.Responses.Models) > 0 {
		return v.Responses.Models
	}
	return v.Models
}

// Pick returns the model of models a run asking for requested uses: that
// one when offered, otherwise the first.
func Pick(models []Model, requested string) Model {
	for _, model := range models {
		if model.ID == requested {
			return model
		}
	}
	if len(models) == 0 {
		return Model{}
	}
	return models[0]
}

// Capability returns the model as the platform lists it, from vendor.
func (m Model) Capability(vendor string, first bool) service.ModelCapability {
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
