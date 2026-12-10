package codex

import (
	"context"
	"errors"
	"fmt"
	"log"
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
	// paths locates the host's Codex files.
	paths *hostPaths
}

// newProvider returns a Provider with its dependencies, keeping a clone of
// profile. accounts is nil when saved accounts are unavailable.
func newProvider(
	projectPreparer service.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accounts *auth.AccountService,
	paths *hostPaths,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
		accounts:              accounts,
		paths:                 paths,
	}
}

// ID returns the Codex provider ID.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderCodex
}

// Parser returns a new Parser that converts req's Codex JSONL output into
// normalized events.
func (p *Provider) Parser(req service.RunRequest) service.LineParser {
	return NewParser(req)
}

// Run runs one Codex turn or context export for req and streams its events to
// emit. With saved accounts, the run's account gets a private CODEX_HOME, or,
// before any account is saved, the host login is leased for the run. After a
// successful run it pulls a refreshed login back from the container and offers
// it to the account vault. It returns service.ErrUnverifiedSession when req
// requires an account home that is not available.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	var run *accountRun
	var releaseAccount func()
	if req.RequireAccountHome && p.accounts == nil {
		return service.ErrUnverifiedSession
	}
	if p.accounts != nil {
		saved, isolated, err := p.accounts.CredentialForRun(ctx, req.AccountID)
		if err != nil {
			return err
		}
		if req.RequireAccountHome && (!isolated || saved.AccountID != req.AccountID) {
			return service.ErrUnverifiedSession
		}
		if isolated {
			run, err = newAccountRun(req, saved, p.paths)
			if err != nil {
				return err
			}
			// Plan-usage reads leave the account alone until this run has
			// offered its refreshed login back.
			defer p.accounts.BeginIsolatedRun(saved.AccountID)()
		} else {
			releaseAccount, err = p.accounts.BeginRunFor(ctx, req.AccountID)
			if err != nil {
				return err
			}
			defer releaseAccount()
		}
	}
	if emit == nil {
		emit = func(service.Event) {}
	}
	if run != nil {
		emit = harnessruntime.EmitForAccount(emit, run.saved.AccountID)
	}
	if req.Provider == "" {
		req.Provider = service.ProviderCodex
	}

	cmd, containerName, err := p.buildCmdForAccount(ctx, req, p.args(req), emit, run)
	if err != nil {
		return err
	}
	if req.RequireAccountHome {
		if err := harnessruntime.VerifyAccountSession(ctx, req.Provider, req.ResumeID, containerName, run.hostHome, run.containerHome); err != nil {
			return err
		}
	}
	if req.ExportsContext() {
		home := filepath.Dir(p.paths.credentialPath())
		if containerName != "" {
			home = containerCodexDir
		}
		if run != nil {
			home = run.hostHome
			if containerName != "" {
				home = run.containerHome
			}
		}
		err = codexharness.ExportContext(ctx, cmd, req, "Codex", emit, containerName, home)
	} else {
		err = codexharness.Run(ctx, cmd, req, "Codex", emit)
	}
	// An isolated account run refreshes only its private home. Pull that exact
	// home back from a project container, then offer it to the matching vault
	// record without changing another chat's credential files.
	if run != nil {
		credentialTouched := err == nil && containerName == ""
		if err == nil && containerName != "" && p.credentialCollector != nil {
			syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
			if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, run.credentials); syncErr != nil {
				log.Printf("codex[%s] sync isolated auth from %s: %v", req.ConversationID, containerName, syncErr)
			}
			cancel()
			credentialTouched = true
		}
		if credentialTouched {
			credential, readErr := run.hostCredential()
			if readErr != nil {
				log.Printf("codex[%s] read isolated account login: %v", req.ConversationID, readErr)
			} else {
				captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
				if captureErr := p.accounts.CaptureRunCredential(captureCtx, run.saved, credential); captureErr != nil {
					log.Printf("codex[%s] keep isolated account login after run: %v", req.ConversationID, captureErr)
				}
				cancel()
			}
		}
		return err
	}

	// A successful legacy run may leave a refreshed login on the host, written by
	// the host CLI or copied back from the project container.
	hostLoginTouched := err == nil && containerName == ""
	if err == nil && containerName != "" && p.credentialCollector != nil {
		syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if syncErr := p.syncCredentialsFromContainer(syncCtx, containerName); syncErr != nil {
			log.Printf("codex[%s] sync auth from %s: %v", req.ConversationID, containerName, syncErr)
		}
		// Check the host login even when the copy failed: the container's
		// login may already have replaced it, as a rejected API-key login
		// does.
		hostLoginTouched = true
	}
	if hostLoginTouched && p.accounts != nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if captureErr := p.accounts.CaptureAfterRun(captureCtx); captureErr != nil {
			log.Printf("codex[%s] keep account login after run: %v", req.ConversationID, captureErr)
		}
	}
	return err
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
		for _, item := range models.Data {
			if item.ContextWindow > 0 && item.EffectiveWindowPct > 0 {
				continue
			}
			details, _ := queryDebugModels(ctx, req, p.paths.host)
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
		return buildCapabilities(models, modes), nil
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

// buildCmd builds the Codex command for req without a saved-account home; see
// buildCmdForAccount.
func (p *Provider) buildCmd(
	ctx context.Context,
	req service.RunRequest,
	args []string,
	emit func(service.Event),
) (*exec.Cmd, string, error) {
	return p.buildCmdForAccount(ctx, req, args, emit, nil)
}

// buildCmdForAccount builds the Codex command for req and returns it with the
// project container's name, or "" for a host run. A host run uses the host
// login, or run's home when set, and fails with ErrCodexAPIKeyAuth on an
// API-key login. A project run prepares the container, copying run's
// credential into it when set. The command outlives ctx cancellation so a turn
// can still be interrupted.
func (p *Provider) buildCmdForAccount(
	ctx context.Context,
	req service.RunRequest,
	args []string,
	emit func(service.Event),
	run *accountRun,
) (*exec.Cmd, string, error) {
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
			return nil, "", err
		}
		// The app-server process must outlive request cancellation long enough for
		// runAppServer to send turn/interrupt and receive the terminal status.
		cmd := exec.CommandContext(context.WithoutCancel(ctx), "codex", args...)
		cmd.Dir = cwd
		cmd.Env = service.WithRuntimeEnvironment(env, req.RuntimeEnv)
		return cmd, "", nil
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
		return nil, "", err
	}
	prefixEnvironment := []string{"HOME=/root", "CODEX_HOME=/root/.codex"}
	binary := p.profile.CLI.Binary
	arguments := args
	if run != nil {
		prefixEnvironment = []string{"HOME=" + filepath.Dir(run.containerHome), "CODEX_HOME=" + run.containerHome}
		binary = "sh"
		arguments = codexAccountContainerArgs(run.containerHome, p.profile.CLI.Binary, args)
	}
	cmd := harnessruntime.BuildContainerCommand(context.WithoutCancel(ctx), harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  prefixEnvironment,
		Secrets:            project.Secrets,
		ExcludedSecrets:    []string{"OPENAI_API_KEY"},
		SuffixEnvironment:  []string{"OPENAI_API_KEY="},
		RuntimeEnvironment: req.RuntimeEnv,
		Binary:             binary,
		Arguments:          arguments,
	})
	return cmd, project.ContainerName, nil
}

// CompactionConfig returns Codex's compaction settings: native history import,
// native session compaction through Run, and tiktoken token counting.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		NativeHistoryImport: true,
		ProbeIncoming:       p.Run,
		IsContextLimit:      compaction.NativeLimit,
		NewCompactor:        compaction.NativeSession(p.Run),
		Tokenizer:           modelTokenizer,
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
