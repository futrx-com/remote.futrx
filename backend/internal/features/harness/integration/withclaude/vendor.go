package withclaude

import (
	"context"
	"net/http"
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Vendor is a model vendor with an Anthropic-compatible endpoint Claude
// Code can use, and what Remote knows about it: where to get a key and how
// to check one, its models, and how to read its plan limits.
type Vendor struct {
	// ID names the vendor in its harness's ID, "withclaude-<ID>", and in
	// the harness's home and persistent state. Changing it is a data
	// migration.
	ID string
	// Label names the vendor, as in "MiniMax (Claude)".
	Label string
	// BaseURL is the vendor's Anthropic-compatible endpoint.
	BaseURL string
	// KeyLabel names the key, KeyURL is where users create one, and
	// KeyURLLabel is that link's label.
	KeyLabel    string
	KeyURL      string
	KeyURLLabel string
	// CheckKey asks the vendor whether it takes a key.
	CheckKey KeyCheck
	// Models are the models offered, the first by default.
	Models []Model
	// FastModel runs Claude Code's background tasks, such as titles.
	FastModel string
	// Env are more variables the vendor asks Claude Code to run with.
	Env []string
	// Quota reads the plan limits of a key, or is nil when Remote reads
	// none for the vendor.
	Quota func(ctx context.Context, key string) ([]service.Quota, error)
}

// KeyCheck asks a vendor, with client, whether it takes key: nil when it
// does, auth.ErrAPIKeyRejected when it does not, and another error when it
// could not say. BearerCheck and MessagesCheck return the usual ones.
type KeyCheck func(ctx context.Context, client *http.Client, key string) error

// Model is one of a vendor's models: its ID at the vendor, its label, and
// its context window in tokens.
type Model struct {
	ID            string
	Label         string
	ContextWindow int
}

// providerID returns the ID of the vendor's harness.
func (v Vendor) providerID() service.ProviderID {
	return service.ProviderID(family + "-" + v.ID)
}

// harnessLabel returns the label of the vendor's harness, such as
// "MiniMax (Claude)".
func (v Vendor) harnessLabel() string {
	return v.Label + " (" + shortLabel + ")"
}

// stateName returns the name of the vendor harness's home, persistent
// device, and host folder.
func (v Vendor) stateName() string {
	return statePrefix + v.ID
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

// keyEnvironment returns the variables every command of the vendor's
// harness runs with besides its key: the endpoint, the model for
// background tasks, no nonessential traffic, and the vendor's own.
func (v Vendor) keyEnvironment() []string {
	environment := []string{baseURLVariable + "=" + v.BaseURL, nonessentialTrafficEnv}
	if v.FastModel != "" {
		environment = append(environment, haikuModelVariable+"="+v.FastModel, smallFastModelVariable+"="+v.FastModel)
	}
	return append(environment, v.Env...)
}

// environment returns the variables that run the model in Claude Code:
// as the main model, behind the opus and sonnet aliases, for subagents,
// and with its context window.
func (m Model) environment() []string {
	environment := []string{
		modelVariable + "=" + m.ID,
		opusModelVariable + "=" + m.ID,
		sonnetModelVariable + "=" + m.ID,
		subagentModelVariable + "=" + m.ID,
	}
	if m.ContextWindow > 0 {
		environment = append(environment, contextWindowVariable+"="+strconv.Itoa(m.ContextWindow))
	}
	return environment
}

// capability returns the model as the platform lists it, from vendor.
func (m Model) capability(vendor string, first bool) service.ModelCapability {
	label := m.Label
	if label == "" {
		label = m.ID
	}
	return service.ModelCapability{ID: m.ID, Label: label, Description: vendor, ContextWindowTokens: m.ContextWindow, ProviderDefault: first}
}
