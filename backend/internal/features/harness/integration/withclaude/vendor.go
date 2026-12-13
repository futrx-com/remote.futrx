package withclaude

import (
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// vendor is a catalog vendor with an Anthropic-compatible endpoint, as its
// Claude Code harness sees it.
type vendor struct {
	vendors.Vendor
}

// Vendors returns the catalog's vendors with an Anthropic-compatible
// endpoint, in catalog order: one harness each.
func Vendors() []vendors.Vendor {
	var claude []vendors.Vendor
	for _, v := range vendors.Catalog() {
		if v.Anthropic != nil {
			claude = append(claude, v)
		}
	}
	return claude
}

// providerID returns the ID of the vendor's harness.
func (v vendor) providerID() service.ProviderID {
	return service.ProviderID(family + "-" + v.ID)
}

// harnessLabel returns the label of the vendor's harness, such as
// "MiniMax (Claude)".
func (v vendor) harnessLabel() string {
	return v.Label + " (" + shortLabel + ")"
}

// homeDir returns the vendor harness's home relative to the user's home:
// a folder named after the vendor in the family's persistent folder.
func (v vendor) homeDir() string {
	return stateDir + "/" + v.ID
}

// models returns the models offered at the vendor's Anthropic-compatible
// endpoint.
func (v vendor) models() []vendors.Model {
	return v.AnthropicModels()
}

// model returns the model a run asking for requested uses: that one when
// the vendor offers it, otherwise the vendor's first.
func (v vendor) model(requested string) vendors.Model {
	return vendors.Pick(v.models(), requested)
}

// keyEnvironment returns the variables every command of the vendor's
// harness runs with besides its key: the endpoint, the model for
// background tasks, no nonessential traffic, and the vendor's own.
func (v vendor) keyEnvironment() []string {
	environment := []string{baseURLVariable + "=" + v.Anthropic.BaseURL, nonessentialTrafficEnv}
	if v.Anthropic.FastModel != "" {
		environment = append(environment, haikuModelVariable+"="+v.Anthropic.FastModel, smallFastModelVariable+"="+v.Anthropic.FastModel)
	}
	return append(environment, v.Anthropic.Env...)
}

// modelEnvironment returns the variables that run model in Claude Code: as
// the main model, behind the opus and sonnet aliases, for subagents, and
// with its context window.
func modelEnvironment(model vendors.Model) []string {
	environment := []string{
		modelVariable + "=" + model.ID,
		opusModelVariable + "=" + model.ID,
		sonnetModelVariable + "=" + model.ID,
		subagentModelVariable + "=" + model.ID,
	}
	if model.ContextWindow > 0 {
		environment = append(environment, contextWindowVariable+"="+strconv.Itoa(model.ContextWindow))
	}
	return environment
}
