package minimax

import (
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Provider runs MiniMax chats in project containers through the Codex app
// server, with MiniMax's own CODEX_HOME, runtime model catalog, and Responses
// endpoint, authenticated by a Token Plan key.
type Provider struct {
	projectPreparer service.ProjectPreparer
	apiKeys         apiKeySource
	models          modelCatalogSource
	runtimeAssets   provisioning.RuntimeAssetProvisioner
	binary          string
	planUsage       tokenPlanReader
}

// apiKeySource supplies the Token Plan keys MiniMax runs use and checks a
// run's access to its account. auth.APIKeyService implements it.
type apiKeySource interface {
	APIKey() (string, bool)
	APIKeyForRun(context.Context, string) (auth.RunAPIKey, bool, error)
	RequireRunAccess(context.Context, string) error
}

// newProvider returns a Provider with its dependencies.
func newProvider(
	projectPreparer service.ProjectPreparer,
	apiKeys apiKeySource,
	models modelCatalogSource,
	runtimeAssets provisioning.RuntimeAssetProvisioner,
	binary string,
	planUsage tokenPlanReader,
) *Provider {
	return &Provider{
		projectPreparer: projectPreparer,
		apiKeys:         apiKeys,
		models:          models,
		runtimeAssets:   runtimeAssets,
		binary:          binary,
		planUsage:       planUsage,
	}
}

// ID returns the MiniMax provider ID.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderMiniMax
}

// Run runs one MiniMax turn or context export for req in its project container
// and streams its events to emit. It acquires the account's key, resolves the
// model against MiniMax's live list, publishes the runtime model catalog, and
// rechecks account access before starting. It returns
// service.ErrUnverifiedSession when req requires a per-account home, which
// MiniMax does not have.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	if req.RequireAccountHome {
		// MiniMax uses one project-wide CLI home for all saved accounts.
		return service.ErrUnverifiedSession
	}
	req.Provider = service.ProviderMiniMax
	if p.apiKeys == nil {
		return ErrMiniMaxAPIKeyMissing
	}
	credential, ok, err := p.apiKeys.APIKeyForRun(ctx, req.AccountID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrMiniMaxAPIKeyMissing
	}
	req.AccountID = credential.AccountID
	key := credential.Key
	if emit == nil {
		emit = func(service.Event) {}
	}
	emit = harnessruntime.EmitForAccount(emit, req.AccountID)
	if p.models == nil {
		return ErrMiniMaxModelDiscoveryUnavailable
	}
	discovered, err := p.models.Models(ctx, key)
	if err != nil {
		return err
	}
	models := make([]string, len(discovered))
	for i, model := range discovered {
		models[i] = model.ID
	}
	req.Model, err = resolveMiniMaxModel(models, req.Model)
	if err != nil {
		return err
	}
	req.Preferences.ReasoningEffort = miniMaxReasoningEffort(req.Model, req.Preferences.ReasoningEffort)
	req.Preferences.ServiceTier = ""
	catalog, err := buildRuntimeModelCatalog(models)
	if err != nil {
		return err
	}

	cmd, container, err := p.buildCmd(ctx, req, p.args(req), key, catalog, emit)
	if err != nil {
		return err
	}
	// Preparation and model discovery may wait on external work. Recheck the
	// pinned account before starting the process with its acquired credential.
	if err := p.apiKeys.RequireRunAccess(ctx, req.AccountID); err != nil {
		return err
	}
	if req.ExportsContext() {
		return codexharness.ExportContext(ctx, cmd, req, MiniMaxLabel, emit, container, MiniMaxContainerHome)
	}
	return codexharness.Run(ctx, cmd, req, MiniMaxLabel, emit)
}

// apiKey returns the key for the first of accountIDs, or for the default
// account when none is given. A source without per-account lookup returns its
// default key. It returns ErrMiniMaxAPIKeyMissing when no key is found.
func (p *Provider) apiKey(accountIDs ...string) (string, error) {
	if p.apiKeys == nil {
		return "", ErrMiniMaxAPIKeyMissing
	}
	accountID := ""
	if len(accountIDs) > 0 {
		accountID = accountIDs[0]
	}
	if source, ok := p.apiKeys.(interface{ APIKeyFor(string) (string, bool) }); ok {
		key, found := source.APIKeyFor(accountID)
		if !found {
			return "", ErrMiniMaxAPIKeyMissing
		}
		return key, nil
	}
	key, ok := p.apiKeys.APIKey()
	if !ok {
		return "", ErrMiniMaxAPIKeyMissing
	}
	return key, nil
}

// Capabilities lists the models MiniMax offers the default key, each context
// window capped at what Codex is configured for. Without a key or a model list
// it returns the fallback capabilities with a warning and an error.
func (p *Provider) Capabilities(ctx context.Context, _ service.CapabilityRequest) (service.Capabilities, error) {
	if p.apiKeys == nil || p.models == nil {
		caps := fallbackCapabilities()
		caps.Warning = "MiniMax models could not be read from the provider"
		return caps, ErrMiniMaxAPIKeyMissing
	}
	key, ok := p.apiKeys.APIKey()
	if !ok {
		caps := fallbackCapabilities()
		caps.Warning = "Add a MiniMax Token Plan subscription key to discover models"
		return caps, ErrMiniMaxAPIKeyMissing
	}
	discovered, err := p.models.Models(ctx, key)
	if err != nil {
		caps := fallbackCapabilities()
		caps.Warning = "MiniMax models could not be read from the provider"
		return caps, fmt.Errorf("minimax capability discovery: %w", err)
	}

	models := make([]service.ModelCapability, 0, len(discovered))
	for index, item := range discovered {
		id := item.ID
		window := item.ContextWindow
		if window <= 0 {
			window = item.ContextLength
		}
		// The app-server can impose a smaller window than the upstream model.
		window = min(window, miniMaxModelContextWindow(id))
		reasoning, defaultReasoning := miniMaxReasoningCapabilities(id)
		models = append(models, service.ModelCapability{
			ID:                     id,
			Label:                  id,
			Description:            MiniMaxLabel,
			ContextWindowTokens:    window,
			ProviderDefault:        index == 0,
			ReasoningEfforts:       reasoning,
			DefaultReasoningEffort: string(defaultReasoning),
		})
	}

	return service.Capabilities{
		Provider:    service.ProviderMiniMax,
		Label:       MiniMaxLabel,
		Source:      service.CapabilitySourceLive,
		Models:      service.WithAutoModel(models, MiniMaxAutoModelLabel),
		Modes:       service.ProviderModes(true),
		DefaultMode: service.RunModeDefault,
	}, nil
}

// args returns the app-server arguments for req with MiniMax's provider
// configuration.
func (p *Provider) args(req service.RunRequest) []string {
	return codexharness.AppServerArgs(miniMaxConfigArgs(req.Model), req)
}

// buildCmd prepares req's project container, publishes modelCatalog into it,
// and returns the app-server command, with apiKey in MINIMAX_API_KEY, and the
// container's name. It fails with ErrProjectRequired outside a project. The
// command outlives ctx cancellation so a turn can still be interrupted.
func (p *Provider) buildCmd(
	ctx context.Context,
	req service.RunRequest,
	args []string,
	apiKey string,
	modelCatalog []byte,
	emit func(service.Event),
) (*exec.Cmd, string, error) {
	if req.ProjectID == "" || p.projectPreparer == nil {
		return nil, "", ErrProjectRequired
	}
	if apiKey == "" {
		return nil, "", ErrMiniMaxAPIKeyMissing
	}
	project, err := p.projectPreparer.Prepare(ctx, service.ProjectPreparationRequest{
		ProjectID:      service.ProjectID(req.ProjectID),
		ConversationID: req.ConversationID,
	}, emit)
	if err != nil {
		return nil, "", err
	}
	if p.runtimeAssets == nil {
		return nil, "", ErrMiniMaxRuntimeUnavailable
	}
	if err := p.runtimeAssets.Ensure(
		ctx,
		project.ContainerName,
		[]provisioning.RuntimeAsset{miniMaxRuntimeCatalogAsset(modelCatalog)},
	); err != nil {
		return nil, "", fmt.Errorf("publish MiniMax model catalog: %w", err)
	}
	runtimeEnvironment := make(map[string]string, len(req.RuntimeEnv)+1)
	for key, value := range req.RuntimeEnv {
		runtimeEnvironment[key] = value
	}
	runtimeEnvironment[MiniMaxAPIKeyEnvironment] = apiKey
	// The app-server process must outlive request cancellation long enough for
	// codexharness.Run to send turn/interrupt and receive the terminal status.
	return harnessruntime.BuildContainerCommand(context.WithoutCancel(ctx), harnessruntime.ContainerCommandSpec{
		ContainerName: project.ContainerName,
		Secrets:       project.Secrets,
		ExcludedSecrets: []string{
			"HOME", "CODEX_HOME", "OPENAI_API_KEY", MiniMaxAPIKeyEnvironment,
		},
		SuffixEnvironment:  []string{"HOME=/root", "CODEX_HOME=" + MiniMaxContainerHome, "OPENAI_API_KEY="},
		RuntimeEnvironment: runtimeEnvironment,
		Binary:             p.binary,
		Arguments:          args,
	}), project.ContainerName, nil
}

// CompactionConfig returns MiniMax's compaction settings: native context-limit
// detection and native session compaction through Run.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
		NewCompactor:   compaction.NativeSession(p.Run),
	}
}

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}

// ReadPlanUsage asks MiniMax's Token Plan API for each saved key. An API key
// does not rotate during the read, so accounts can be read independently of
// running chats. Pay-as-you-go keys are rejected by the existing key service.
func (p *Provider) ReadPlanUsage(ctx context.Context) []service.AccountPlanUsage {
	if p.apiKeys == nil {
		return nil
	}
	if accounts, ok := p.apiKeys.(interface {
		AccountsSnapshot() auth.AccountsSnapshot
		AccountsEnabled() bool
	}); ok && accounts.AccountsEnabled() {
		snapshot := accounts.AccountsSnapshot()
		usages := make([]service.AccountPlanUsage, 0, len(snapshot.Items))
		for _, account := range snapshot.Items {
			usages = append(usages, p.readAccountPlanUsage(ctx, account.ID))
		}
		return usages
	}
	if _, ok := p.apiKeys.APIKey(); !ok {
		return nil
	}
	return []service.AccountPlanUsage{p.readAccountPlanUsage(ctx, "")}
}

// readAccountPlanUsage reads the Token Plan quota windows for accountID's key,
// or the default key when accountID is empty, recording any failure in the
// result's Err.
func (p *Provider) readAccountPlanUsage(ctx context.Context, accountID string) service.AccountPlanUsage {
	usage := service.AccountPlanUsage{AccountID: accountID}
	key, err := p.apiKey(accountID)
	if err != nil {
		usage.Err = err
		return usage
	}
	rows, err := p.planUsage.tokenPlan(ctx, key)
	if err != nil {
		usage.Err = err
		return usage
	}
	usage.Windows, usage.Err = miniMaxPlanWindows(rows, time.Now())
	return usage
}
