// Package withcodex runs OpenAI's Codex CLI against other vendors' models
// through their Responses API endpoints: one harness per vendor, such as
// "DeepSeek (Codex)". Each Adapter drives Codex's app server as the codex
// package does, with the vendor's model provider, key, and model catalog.
package withcodex

import (
	"context"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Adapter is the RemoteHarnessAdapter of Codex with one vendor's models;
// its Preparer, which picks the run's model among the vendor's and
// publishes their catalog; its KeyValidator; its ContextExporter for
// handoffs; its ImageViewer; and its HistoryImporter. It checks keys with
// client, or a default one when nil. A vendor with plan limits Remote reads
// gets a quotaAdapter.
type Adapter struct {
	vendor vendor
	client *http.Client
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
	_ adapter.ImageViewer          = Adapter{}
	_ adapter.HistoryImporter      = Adapter{}
	_ adapter.QuotaReader          = quotaAdapter{}
)

// newAdapter returns v's adapter, checking keys with client: with a
// QuotaReader when the vendor has plan limits Remote reads.
func newAdapter(v vendors.Vendor, client *http.Client) adapter.RemoteHarnessAdapter {
	base := Adapter{vendor: vendor{v}, client: client}
	if v.Quota != nil {
		return quotaAdapter{base}
	}
	return base
}

// Manifest returns the vendor harness's manifest.
func (a Adapter) Manifest() adapter.Manifest {
	return manifest(a.vendor)
}

// Launch starts the app server for run, which Prepare resolved, with the
// vendor's model provider and the published model catalog. It runs in
// project containers only.
func (a Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if at.Scope != adapter.ScopeProject {
		return adapter.LaunchSpec{}, ErrProjectRequired
	}
	args, err := codexharness.LaunchArgs(a.vendor.configArgs(a.vendor.model(run.Request.Model)), run)
	if err != nil {
		return adapter.LaunchSpec{}, err
	}
	return adapter.LaunchSpec{Args: args}, nil
}

// NewProtocol returns the app-server protocol of one run.
func (a Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return codexharness.NewProtocol(run, a.vendor.harnessLabel())
}

// ClassifyFailure adds nothing: the protocol types the failures the app
// server reports.
func (Adapter) ClassifyFailure(adapter.Failure) error {
	return nil
}

// Capabilities lists the vendor's models, the first by default, with
// Codex's default and plan modes. Without a key the same list is a
// fallback, with a warning and ErrNoKey.
func (a Adapter) Capabilities(_ context.Context, login adapter.Login) (service.Capabilities, error) {
	offered := a.vendor.models()
	models := make([]service.ModelCapability, len(offered))
	for index, model := range offered {
		models[index] = model.Capability(a.vendor.Label, index == 0)
	}
	caps := service.Capabilities{
		Provider: a.vendor.providerID(), Label: a.vendor.harnessLabel(), Source: service.CapabilitySourceLive,
		Models: models, Modes: service.ProviderModes(true), DefaultMode: service.RunModeDefault,
	}
	if login.Keys[a.vendor.KeyVariable] == "" {
		caps.Source = service.CapabilitySourceFallback
		caps.Warning = "Add a " + a.vendor.KeyLabel + " in Settings → Harnesses to use " + a.vendor.harnessLabel()
		return caps, ErrNoKey
	}
	return caps, nil
}

// Prepare picks the run's model among the vendor's, the first when it
// names another, drops the effort and service tier, and returns the
// vendor's model catalog to publish where Launch points the app server.
func (a Adapter) Prepare(_ context.Context, run adapter.Run, _ adapter.Login) (adapter.Preparation, error) {
	catalog, err := a.vendor.catalog()
	if err != nil {
		return adapter.Preparation{}, err
	}
	run.Request = a.resolve(run.Request)
	return adapter.Preparation{Run: run, Assets: []provisioning.RuntimeAsset{codexharness.CatalogAsset(catalog, a.vendor.home())}}, nil
}

// ValidateKeyFormat rejects a key that cannot be one.
func (a Adapter) ValidateKeyFormat(_ string, keys map[string]string) error {
	return vendors.CheckFormat(keys[a.vendor.KeyVariable])
}

// ValidateKey checks the key's format, then asks the vendor whether it
// takes it.
func (a Adapter) ValidateKey(ctx context.Context, _ string, keys map[string]string) error {
	key := keys[a.vendor.KeyVariable]
	if err := vendors.CheckFormat(key); err != nil {
		return err
	}
	return a.vendor.CheckKey(ctx, a.client, key)
}

// ExportContext compacts a thread for a handoff through the app server in
// the run's container, with the request's model picked among the vendor's
// and the model catalog the thread's runs published; see
// codexharness.Export.
func (a Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrProjectRequired
	}
	req = a.resolve(req)
	return codexharness.Export(ctx, login.Machine, req, a.vendor.harnessLabel(), a.vendor.configArgs(a.vendor.model(req.Model)))
}

// ViewsImages reports whether the vendor's model takes images.
func (a Adapter) ViewsImages(model string) bool {
	return a.vendor.model(model).Images
}

// HistoryInput quotes another harness's history ahead of prompt, within
// the app server's limit for one turn.
func (Adapter) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}

// resolve returns req running the vendor's model it names, or the
// vendor's first, without an effort or service tier.
func (a Adapter) resolve(req service.RunRequest) service.RunRequest {
	req.Model = a.vendor.model(req.Model).ID
	req.Preferences.ReasoningEffort = ""
	req.Preferences.ServiceTier = ""
	return req
}

// ReadQuota reads the plan limits of the login's key from the vendor.
func (a quotaAdapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	key := login.Keys[a.vendor.KeyVariable]
	if key == "" {
		return nil, ErrNoKey
	}
	return a.vendor.Quota(ctx, key)
}
