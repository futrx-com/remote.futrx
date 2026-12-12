package codex

import (
	"context"
	"errors"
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

// Provider runs Codex chats through the Codex app server on the host or in a
// project container, and reports Codex's models and plan limits. A run on a
// saved account uses that account's private CODEX_HOME.
type Provider struct {
	projectPreparer       service.ProjectPreparer
	credentialCollector   provisioning.CredentialCollector
	profile               provisioning.Profile
	credentialSyncTimeout time.Duration
	// accounts is nil when saved accounts are unavailable.
	accounts *auth.AccountService
	// accountAuthorizer decides whether the caller may use the host login
	// when saved accounts are unavailable.
	accountAuthorizer auth.AccountAuthorizer
	// paths locates the host's Codex files.
	paths *hostPaths
}

// newProvider returns a Provider with its dependencies, keeping a clone of
// profile. accounts is nil when saved accounts are unavailable;
// accountAuthorizer then decides who may run on the host login.
func newProvider(
	projectPreparer service.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accounts *auth.AccountService,
	accountAuthorizer auth.AccountAuthorizer,
	paths *hostPaths,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
		accounts:              accounts,
		accountAuthorizer:     accountAuthorizer,
		paths:                 paths,
	}
}

// ID returns the Codex provider ID.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderCodex
}

// SkillFolders returns the folders holding the skills Codex reads: in a
// project, the project's skills and the workspace's .codex/skills, which the
// platform links to them; on the server, the skills in Codex's home and in
// the user's .agents/skills.
func (p *Provider) SkillFolders(workspace string) []service.SkillFolder {
	if workspace != "" {
		return []service.SkillFolder{
			{Path: filepath.Join(workspace, ".agents", "skills"), Source: service.SkillSourceProject},
			{Path: filepath.Join(workspace, ".codex", "skills"), Source: service.SkillSourceProject},
		}
	}
	folders := []service.SkillFolder{{Path: filepath.Join(p.paths.homeDir(), "skills"), Source: service.SkillSourceUser}}
	if home := p.paths.host.Home; home != "" {
		folders = append(folders, service.SkillFolder{Path: filepath.Join(home, ".agents", "skills"), Source: service.SkillSourceUser})
	}
	return folders
}

// Parser returns a new Parser that converts req's Codex JSONL output into
// normalized events.
func (p *Provider) Parser(req service.RunRequest) service.LineParser {
	return NewParser(req)
}

// Run runs one Codex turn or context export for req through the shared turn
// runner and streams its events to emit, with its selected skills mentioned
// ahead of the prompt. Access is
// runtime.SavedAccountAccess: a run on a saved account gets a private
// CODEX_HOME, and before any account is saved the host login is leased for
// the run; without saved accounts the caller must be allowed to use the host
// login. After a successful run a refreshed login is pulled back from a
// project container and offered to the account vault. It returns
// harness.ErrUnverifiedSession when req requires an account home that is not
// available.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	req.Prompt = codexharness.PromptWithSkills(req.Skills, req.Prompt)
	return harnessruntime.RunTurn(ctx, harnessruntime.TurnSpec{
		Provider: service.ProviderCodex,
		Access:   harnessruntime.SavedAccountAccess(service.ProviderCodex, p.accounts, p.accountAuthorizer),
		Prepare:  p.prepare,
		Execute:  p.execute,
		WriteBack: &harnessruntime.CredentialWriteBack{
			Collector:       p.credentialCollector,
			Timeout:         p.credentialSyncTimeout,
			Accounts:        p.accounts,
			HostCredentials: p.profile.Credentials,
			SyncHost:        p.syncCredentialsFromContainer,
		},
	}, req, emit)
}

// prepare materializes the private CODEX_HOME of the turn's saved account,
// when it has one, and prepares the host or project target Codex runs in.
func (p *Provider) prepare(ctx context.Context, turn *harnessruntime.Turn) error {
	var run *accountRun
	if turn.Account != nil {
		var err error
		run, err = newAccountRun(turn.Request, *turn.Account, p.paths)
		if err != nil {
			return err
		}
		turn.AccountHome = &harnessruntime.AccountHome{
			HostHome:       run.hostHome,
			ContainerHome:  run.containerHome,
			Credentials:    run.credentials,
			ReadCredential: run.hostCredential,
		}
	}
	target, binary, err := p.prepareTarget(ctx, turn.Request, turn.Emit, run)
	if err != nil {
		return err
	}
	turn.Target, turn.Binary = target, binary
	return nil
}

// execute runs one prepared Codex turn through the app server: a context
// export extracts the checkpoint its native compaction appends, and any other
// request runs an ordinary turn.
func (p *Provider) execute(ctx context.Context, turn *harnessruntime.Turn) error {
	req := turn.Request
	cmd := p.command(ctx, turn.Target, turn.Binary, req)
	if req.ExportsContext() {
		return codexharness.ExportContext(ctx, cmd, req, "Codex", turn.Emit, turn.ContainerName(), p.exportHome(turn))
	}
	return codexharness.Run(ctx, cmd, req, "Codex", turn.Emit)
}

// exportHome returns the Codex home a context export reads its rollout from:
// the saved account's private home when the turn has one, otherwise the host
// login's home, each as seen inside the project container for a project run.
func (p *Provider) exportHome(turn *harnessruntime.Turn) string {
	containerName := turn.ContainerName()
	if turn.AccountHome != nil {
		if containerName != "" {
			return turn.AccountHome.ContainerHome
		}
		return turn.AccountHome.HostHome
	}
	if containerName != "" {
		return containerCodexDir
	}
	return filepath.Dir(p.paths.credentialPath())
}

// Capabilities reads Codex's models and collaboration modes from the app
// server, filling missing context windows from `codex debug models`. When the
// app server fails it uses the debug catalog without modes, and when both fail
// it returns the fallback capabilities with the joined error.
func (p *Provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	models, modes, err := queryAppServerCapabilities(ctx, req, p.paths.host)
	if err == nil {
		// model/list provides selections; debug models also advertises the
		// effective account catalog window on CLI versions omitting it here.
		var windowsErr error
		for _, item := range models.Data {
			if item.ContextWindow > 0 && item.EffectiveWindowPct > 0 {
				continue
			}
			details, detailsErr := queryDebugModels(ctx, req, p.paths.host)
			windowsErr = detailsErr
			windows := make(map[string]modelListItem, len(details.Data))
			for _, d := range details.Data {
				windows[d.Model] = d
			}
			for i, d := range models.Data {
				info := windows[firstNonEmpty(d.Model, d.ID)]
				if d.ContextWindow == 0 {
					models.Data[i].ContextWindow = info.ContextWindow
				}
				if d.EffectiveWindowPct == 0 {
					models.Data[i].EffectiveWindowPct = info.EffectiveWindowPct
				}
			}
			break
		}
		caps := buildCapabilities(models, modes)
		if windowsErr != nil {
			// Without windows a handoff cannot measure what fits this model,
			// so the catalog counts as degraded and is read again sooner.
			caps.Warning = "Codex context windows could not be read from the CLI"
		}
		return caps, nil
	}

	// If app-server discovery fails, including on older builds without
	// model/list, the debug catalog preserves structured live model, effort, and
	// service-tier data but cannot report collaboration modes.
	debugModels, debugErr := queryDebugModels(ctx, req, p.paths.host)
	if debugErr == nil {
		caps := buildCapabilities(debugModels, collaborationModeListResponse{})
		caps.Warning = "Codex mode discovery is unavailable in this CLI version"
		return caps, nil
	}

	caps := fallbackCapabilities()
	caps.Warning = "Codex capabilities could not be read from the CLI"
	return caps, fmt.Errorf("codex capability discovery: %w", errors.Join(err, debugErr))
}

// args returns the app-server arguments for req, with no provider-specific
// configuration.
func (p *Provider) args(req service.RunRequest) []string {
	return codexharness.AppServerArgs(nil, req)
}

// prepareTarget returns where Codex runs for req and the binary it runs. A
// host run uses the host login, or run's home when set, and fails with
// ErrCodexAPIKeyAuth on an API-key login. A project run prepares the
// container, copying run's credential into it when set; with run, the binary
// is wrapped in a shell that links the shared Codex state into run's home
// first.
func (p *Provider) prepareTarget(
	ctx context.Context,
	req service.RunRequest,
	emit func(service.Event),
	run *accountRun,
) (harnessruntime.Target, string, error) {
	cwd := req.Cwd
	if cwd == "" {
		cwd = p.paths.host.Home
		if cwd == "" {
			cwd = "/root"
		}
	}

	if req.ProjectID == "" || p.projectPreparer == nil {
		authPath := p.paths.credentialPath()
		env := codexEnv(p.paths.host.Variables())
		if run != nil {
			authPath = filepath.Join(run.hostHome, "auth.json")
			env = isolatedCodexAuthEnvFor(p.paths.host.Variables(), run.hostHome)
		}
		if err := ensureSubscriptionAuth(authPath); err != nil {
			return harnessruntime.Target{}, "", err
		}
		return harnessruntime.Target{
			Dir: cwd,
			Env: service.WithRuntimeEnvironment(env, req.RuntimeEnv),
		}, "codex", nil
	}

	var credentials *provisioning.CredentialSpec
	if run != nil {
		value := run.credentials.Clone()
		credentials = &value
	}
	project, err := p.projectPreparer.Prepare(ctx, service.ProjectPreparationRequest{
		ProjectID:      service.ProjectID(req.ProjectID),
		ConversationID: req.ConversationID,
		Credentials:    credentials,
	}, emit)
	if err != nil {
		return harnessruntime.Target{}, "", err
	}
	target := harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=/root", "CODEX_HOME=/root/.codex"},
		Secrets:            project.Secrets,
		ExcludedSecrets:    []string{"OPENAI_API_KEY"},
		SuffixEnvironment:  []string{"OPENAI_API_KEY="},
		RuntimeEnvironment: req.RuntimeEnv,
	}}
	if run != nil {
		containerHome := run.containerHome
		target.Container.PrefixEnvironment = []string{"HOME=" + filepath.Dir(containerHome), "CODEX_HOME=" + containerHome}
		target.Wrap = func(binary string, args []string) (string, []string) {
			return "sh", codexAccountContainerArgs(containerHome, binary, args)
		}
	}
	return target, p.profile.CLI.Binary, nil
}

// command builds Codex's app-server process for req in target. The process
// outlives ctx's cancellation so a turn can still be interrupted.
func (p *Provider) command(ctx context.Context, target harnessruntime.Target, binary string, req service.RunRequest) *exec.Cmd {
	// The app-server process must outlive request cancellation long enough for
	// runAppServer to send turn/interrupt and receive the terminal status.
	return target.Command(context.WithoutCancel(ctx), binary, p.args(req)...)
}

// CompactionConfig returns Codex's compaction settings: native history import,
// native session compaction through Run, tiktoken token counting, and the
// default compaction rules.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		NativeHistoryImport: true,
		ProbeIncoming:       p.Run,
		IsContextLimit:      compaction.NativeLimit,
		NewCompactor:        compaction.NativeSession(p.Run),
		Tokenizer:           modelTokenizer,
		Rules:               compaction.DefaultRules(),
	}
}

// syncCredentialsFromContainer copies the host login's credential files back
// from containerName, then returns ErrCodexAPIKeyAuth if the copied login is an
// API key.
func (p *Provider) syncCredentialsFromContainer(ctx context.Context, containerName string) error {
	if err := p.credentialCollector.SyncFromContainer(ctx, containerName, p.profile.Credentials); err != nil {
		return err
	}
	if codexAuthUsesAPIKey(p.profile.Credentials.Files[0].HostPath) {
		return ErrCodexAPIKeyAuth
	}
	return nil
}

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}

// ReadPlanUsage asks the Codex app server for each account's rate limits
// through account/rateLimits/read, the request Codex's /status is built
// from. The app server refreshes an expired sign-in as a run would, and no
// turn is started, so a read spends none of the plan.
//
// Saved accounts are read one at a time in private CODEX_HOMEs, except while
// a chat runs on one: the chat reports that account's limits itself, and a
// read could refresh the login the chat still uses. The host login is read
// only while no saved account is active, because only then do chats without a
// pinned account run on it, and account changes wait for that read. A Snap
// build ignores CODEX_HOME, so there only the host login can be read, and it
// belongs to the active account.
func (p *Provider) ReadPlanUsage(ctx context.Context) []service.AccountPlanUsage {
	return planUsageReader{accounts: p.accounts, paths: p.paths, credentialSyncTimeout: p.credentialSyncTimeout}.read(ctx)
}
