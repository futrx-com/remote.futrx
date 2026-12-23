// Package withclaude runs Anthropic's Claude Code CLI against other
// vendors' models through their Anthropic-compatible endpoints: one
// harness per vendor, such as "MiniMax (Claude)". Each Adapter drives the
// CLI as the claude package does, with the vendor's endpoint, key, and
// models in its environment.
package withclaude

import (
	"context"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Adapter is the RemoteHarnessAdapter of Claude Code with one vendor's
// models; its Preparer, which picks the run's model among the vendor's;
// its KeyValidator; and its ContextExporter for handoffs. It checks keys
// and reads the vendor's model list with client, or a default one when
// nil, and keeps the models offered to each key in offered.
type Adapter struct {
	vendor  vendor
	client  *http.Client
	offered *offeredModels
}

// quotaAdapter is the Adapter of a vendor with plan limits Remote reads,
// with its QuotaReader.
type quotaAdapter struct {
	Adapter
}

var (
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.Preparer             = Adapter{}
	_ adapter.KeyValidator         = Adapter{}
	_ adapter.ContextExporter      = Adapter{}
	_ adapter.QuotaReader          = quotaAdapter{}
)

// newAdapter returns v's adapter, checking keys with client: with a
// QuotaReader when the vendor has plan limits Remote reads.
func newAdapter(v vendors.Vendor, client *http.Client) adapter.RemoteHarnessAdapter {
	base := Adapter{vendor: vendor{v}, client: client, offered: newOfferedModels(vendor{v}, client)}
	if v.Quota != nil {
		return quotaAdapter{base}
	}
	return base
}

// Manifest returns the vendor harness's manifest.
func (a Adapter) Manifest() adapter.Manifest {
	return manifest(a.vendor)
}

// Launch returns Claude Code's arguments for run, which Prepare resolved,
// as for Claude, with the run's model in the variables that choose Claude
// Code's models. It runs in project containers only.
func (a Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if at.Scope != adapter.ScopeProject {
		return adapter.LaunchSpec{}, ErrProjectRequired
	}
	spec, err := claude.Adapter{}.Launch(run, at)
	if err != nil {
		return adapter.LaunchSpec{}, err
	}
	spec.Env = append(spec.Env, modelEnvironment(a.offered.model(run.Request.Model))...)
	return spec, nil
}

// NewProtocol returns Claude Code's stream-json protocol of one run.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return claude.Adapter{}.NewProtocol(run)
}

// ClassifyFailure types the failure as Claude's adapter does.
func (Adapter) ClassifyFailure(failure adapter.Failure) error {
	return claude.Adapter{}.ClassifyFailure(failure)
}

// Capabilities lists the models the vendor offers the login's key, the
// first by default, with Claude Code's default and plan modes. Without a
// key the catalog's models are a fallback, with a warning and ErrNoKey.
func (a Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	offered := a.offered.forKey(ctx, login.Keys[tokenVariable])
	models := make([]service.ModelCapability, len(offered))
	for index, model := range offered {
		models[index] = model.Capability(a.vendor.Label, index == 0)
	}
	caps := service.Capabilities{
		Provider: a.vendor.providerID(), Label: a.vendor.harnessLabel(), Source: service.CapabilitySourceLive,
		Models: models, Modes: service.ProviderModes(true), DefaultMode: service.RunModeDefault,
	}
	if login.Keys[tokenVariable] == "" {
		caps.Source = service.CapabilitySourceFallback
		caps.Warning = "Add a " + a.vendor.KeyLabel + " in Settings → Harnesses to use " + a.vendor.harnessLabel()
		return caps, ErrNoKey
	}
	return caps, nil
}

// Prepare picks the run's model among the ones the vendor offers the
// login's key, the first when it names another, and drops the effort and
// service tier, which are Claude models' settings.
func (a Adapter) Prepare(ctx context.Context, run adapter.Run, login adapter.Login) (adapter.Preparation, error) {
	run.Request = a.resolve(a.offered.forKey(ctx, login.Keys[tokenVariable]), run.Request)
	return adapter.Preparation{Run: run}, nil
}

// ValidateKeyFormat rejects a key that cannot be one.
func (Adapter) ValidateKeyFormat(_ string, keys map[string]string) error {
	return vendors.CheckFormat(keys[tokenVariable])
}

// ValidateKey checks the key's format, then asks the vendor whether it
// takes it.
func (a Adapter) ValidateKey(ctx context.Context, _ string, keys map[string]string) error {
	key := keys[tokenVariable]
	if err := vendors.CheckFormat(key); err != nil {
		return err
	}
	return a.vendor.CheckKey(ctx, a.client, key)
}

// ExportContext reads or compacts a session for a handoff as Claude's
// adapter does, in the run's container, with the request's model picked
// among the ones the vendor offers the login's key.
func (a Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrProjectRequired
	}
	return claude.Adapter{}.ExportContext(ctx, a.resolve(a.offered.forKey(ctx, login.Keys[tokenVariable]), req), login)
}

// resolve returns req running the model of offered it names, or the
// first, without an effort or service tier.
func (a Adapter) resolve(offered []vendors.Model, req service.RunRequest) service.RunRequest {
	req.Model = vendors.Pick(offered, req.Model).ID
	req.Preferences.ReasoningEffort = ""
	req.Preferences.ServiceTier = ""
	return req
}

// ReadQuota reads the plan limits of the login's key from the vendor.
func (a quotaAdapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	key := login.Keys[tokenVariable]
	if key == "" {
		return nil, ErrNoKey
	}
	return a.vendor.Quota(ctx, key)
}
