package minimax

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Adapter is MiniMax's RemoteHarnessAdapter, which runs turns through the
// Codex CLI's app server against MiniMax's endpoint; its Preparer, which
// resolves the model against those the run's key may use and publishes
// their catalog; its KeyValidator; its QuotaReader for the Token Plan's
// limits; its ContextExporter for handoffs; its ImageViewer; and its
// HistoryImporter. It sends its API requests to endpoints.
type Adapter struct {
	endpoints APIEndpoints
}

var (
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.Preparer             = Adapter{}
	_ adapter.KeyValidator         = Adapter{}
	_ adapter.QuotaReader          = Adapter{}
	_ adapter.ContextExporter      = Adapter{}
	_ adapter.ImageViewer          = Adapter{}
	_ adapter.HistoryImporter      = Adapter{}
)

// Manifest returns MiniMax's manifest.
func (Adapter) Manifest() adapter.Manifest {
	return manifest()
}

// Launch starts the app server for run, which Prepare resolved, with
// MiniMax's model provider and the published model catalog. MiniMax runs
// in project containers only.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if at.Scope != adapter.ScopeProject {
		return adapter.LaunchSpec{}, ErrProjectRequired
	}
	args, err := codexharness.LaunchArgs(miniMaxConfigArgs(run.Request.Model, MiniMaxContainerCatalog), run)
	if err != nil {
		return adapter.LaunchSpec{}, err
	}
	return adapter.LaunchSpec{Args: args}, nil
}

// NewProtocol returns the app-server protocol of one run.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return codexharness.NewProtocol(run, MiniMaxLabel)
}

// ClassifyFailure adds nothing: the protocol types the failures the app
// server reports.
func (Adapter) ClassifyFailure(adapter.Failure) error {
	return nil
}

// Capabilities lists the MiniMax models the login's key may use, from
// MiniMax's model list.
func (a Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	return capabilities(ctx, a.endpoints, login.Keys[MiniMaxAPIKeyEnvironment])
}

// Prepare resolves run's model against the models its key may use, the
// first when it names none, keeps the efforts that model takes and no
// service tier, and returns the models' catalog to publish where Launch
// points the app server.
func (a Adapter) Prepare(ctx context.Context, run adapter.Run, login adapter.Login) (adapter.Preparation, error) {
	model, catalog, err := resolve(ctx, a.endpoints, login.Keys[MiniMaxAPIKeyEnvironment], run.Request.Model)
	if err != nil {
		return adapter.Preparation{}, err
	}
	req := &run.Request
	req.Model = model
	req.Preferences.ReasoningEffort = miniMaxReasoningEffort(model, req.Preferences.ReasoningEffort)
	req.Preferences.ServiceTier = ""
	return adapter.Preparation{Run: run, Assets: []provisioning.RuntimeAsset{miniMaxRuntimeCatalogAsset(catalog)}}, nil
}

// ValidateKeyFormat accepts only Token Plan subscription keys.
func (a Adapter) ValidateKeyFormat(_ string, keys map[string]string) error {
	return validator(a.endpoints).ValidateAPIKeyFormat(keys[MiniMaxAPIKeyEnvironment])
}

// ValidateKey asks MiniMax's Token Plan endpoint about the key.
func (a Adapter) ValidateKey(ctx context.Context, _ string, keys map[string]string) error {
	return validator(a.endpoints).ValidateAPIKey(ctx, keys[MiniMaxAPIKeyEnvironment])
}

// ReadQuota reads the coding Token Plan's limits of the login's key.
func (a Adapter) ReadQuota(ctx context.Context, login adapter.Login) ([]service.Quota, error) {
	return readQuota(ctx, a.endpoints, login.Keys[MiniMaxAPIKeyEnvironment])
}

// ExportContext compacts a MiniMax thread for a handoff through the app
// server in the run's container, with the request's model resolved against
// those its key may use, and the model catalog the thread's runs published
// in the container's MiniMax home; see codexharness.Export.
func (a Adapter) ExportContext(ctx context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	if login.Machine == nil {
		return adapter.ContextExport{}, ErrProjectRequired
	}
	model, _, err := resolve(ctx, a.endpoints, login.Keys[MiniMaxAPIKeyEnvironment], req.Model)
	if err != nil {
		return adapter.ContextExport{}, err
	}
	req.Model = model
	return codexharness.Export(ctx, login.Machine, req, MiniMaxLabel, miniMaxConfigArgs(model, MiniMaxContainerCatalog))
}

// ViewsImages reports whether model takes image input: MiniMax-M3 and
// later do; the text-only M2 and older do not.
func (Adapter) ViewsImages(model string) bool {
	return miniMaxViewsImages(model)
}

// HistoryInput quotes another harness's history ahead of prompt, within
// the app server's limit for one turn.
func (Adapter) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}
