package minimax

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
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
// through the shared turn runner and streams its events to emit, with its
// selected skills mentioned ahead of the prompt. A run uses
// the Token Plan key the caller may use (runtime.APIKeyAccess), pinned to the
// key's account and rechecked after preparation, and returns
// ErrMiniMaxAPIKeyMissing without one. MiniMax uses one project-wide CLI home
// for all saved accounts, so a run that requires a per-account home returns
// harness.ErrUnverifiedSession. Preparation resolves the model against
// MiniMax's live list and publishes the runtime model catalog.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	req.Prompt = codexharness.PromptWithSkills(req.Skills, req.Prompt)
	return harnessruntime.RunTurn(ctx, harnessruntime.TurnSpec{
		Provider: service.ProviderMiniMax,
		Access:   harnessruntime.APIKeyAccess(p.apiKeys, ErrMiniMaxAPIKeyMissing),
		Prepare:  p.prepare,
		Execute:  p.execute,
	}, req, emit)
}

// prepare runs the turn as MiniMax, resolves its model against the models
// MiniMax lists for the turn's key, adapts the reasoning effort to the model
// and clears the service tier, and prepares the project target with the
// runtime model catalog published into it. It returns
// ErrMiniMaxModelDiscoveryUnavailable without a model source.
func (p *Provider) prepare(ctx context.Context, turn *harnessruntime.Turn) error {
	turn.Request.Provider = service.ProviderMiniMax
	if p.models == nil {
		return ErrMiniMaxModelDiscoveryUnavailable
	}
	discovered, err := p.models.Models(ctx, turn.APIKey)
	if err != nil {
		return err
	}
	models := make([]string, len(discovered))
	for i, model := range discovered {
		models[i] = model.ID
	}
	req := &turn.Request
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
	target, binary, err := p.prepareTarget(ctx, turn.Request, turn.APIKey, catalog, turn.Emit)
	if err != nil {
		return err
	}
	turn.Target, turn.Binary = target, binary
	return nil
}

// execute runs one prepared MiniMax turn through the Codex app server, or
// exports its context when the turn is a context operation.
func (p *Provider) execute(ctx context.Context, turn *harnessruntime.Turn) error {
	req, emit := turn.Request, turn.Emit
	cmd := p.command(ctx, turn.Target, turn.Binary, req)
	if req.ExportsContext() {
		return codexharness.ExportContext(ctx, cmd, req, MiniMaxLabel, emit, turn.ContainerName(), MiniMaxContainerHome)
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

// prepareTarget prepares req's project container, publishes modelCatalog
// into it, and returns the container target, with apiKey in MINIMAX_API_KEY,
// and the app-server binary to run there. It fails with ErrProjectRequired
// outside a project.
func (p *Provider) prepareTarget(
	ctx context.Context,
	req service.RunRequest,
	apiKey string,
	modelCatalog []byte,
	emit func(service.Event),
) (harnessruntime.Target, string, error) {
	if req.ProjectID == "" || p.projectPreparer == nil {
		return harnessruntime.Target{}, "", ErrProjectRequired
	}
	if apiKey == "" {
		return harnessruntime.Target{}, "", ErrMiniMaxAPIKeyMissing
	}
	project, err := p.projectPreparer.Prepare(ctx, service.ProjectPreparationRequest{
		ProjectID:      service.ProjectID(req.ProjectID),
		ConversationID: req.ConversationID,
	}, emit)
	if err != nil {
		return harnessruntime.Target{}, "", err
	}
	if p.runtimeAssets == nil {
		return harnessruntime.Target{}, "", ErrMiniMaxRuntimeUnavailable
	}
	if err := p.runtimeAssets.Ensure(
		ctx,
		project.ContainerName,
		[]provisioning.RuntimeAsset{miniMaxRuntimeCatalogAsset(modelCatalog)},
	); err != nil {
		return harnessruntime.Target{}, "", fmt.Errorf("publish MiniMax model catalog: %w", err)
	}
	runtimeEnvironment := make(map[string]string, len(req.RuntimeEnv)+1)
	for key, value := range req.RuntimeEnv {
		runtimeEnvironment[key] = value
	}
	runtimeEnvironment[MiniMaxAPIKeyEnvironment] = apiKey
	return harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
		ContainerName: project.ContainerName,
		Secrets:       project.Secrets,
		ExcludedSecrets: []string{
			"HOME", "CODEX_HOME", "OPENAI_API_KEY", MiniMaxAPIKeyEnvironment,
		},
		SuffixEnvironment:  []string{"HOME=/root", "CODEX_HOME=" + MiniMaxContainerHome, "OPENAI_API_KEY="},
		RuntimeEnvironment: runtimeEnvironment,
	}}, p.binary, nil
}

// command builds the app-server process for req in target. The process
// outlives ctx cancellation so a turn can still be interrupted.
func (p *Provider) command(ctx context.Context, target harnessruntime.Target, binary string, req service.RunRequest) *exec.Cmd {
	// The app-server process must outlive request cancellation long enough for
	// codexharness.Run to send turn/interrupt and receive the terminal status.
	return target.Command(context.WithoutCancel(ctx), binary, p.args(req)...)
}

// SkillFolders returns the folders holding the skills MiniMax reads in a
// project: the project's skills and the workspace's .minimax/skills, which
// the platform links to them. MiniMax runs only in projects.
func (p *Provider) SkillFolders(workspace string) []service.SkillFolder {
	if workspace == "" {
		return nil
	}
	return []service.SkillFolder{
		{Path: filepath.Join(workspace, ".agents", "skills"), Source: service.SkillSourceProject},
		{Path: filepath.Join(workspace, ".minimax", "skills"), Source: service.SkillSourceProject},
	}
}

// CompactionConfig returns MiniMax's compaction settings: native context-limit
// detection, native session compaction through Run, the default compaction
// rules, and which models can view the images a handoff saves.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
		NewCompactor:   compaction.NativeSession(p.Run),
		Rules:          compaction.DefaultRules(),
		ViewsImages:    miniMaxViewsImages,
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
