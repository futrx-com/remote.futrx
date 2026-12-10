package claude

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Provider runs Claude Code headless on the host or in a project container,
// optionally under a saved account's isolated login, and reports Claude's
// capabilities.
type Provider struct {
	projectPreparer       service.ProjectPreparer
	credentialCollector   provisioning.CredentialCollector
	profile               provisioning.Profile
	credentialSyncTimeout time.Duration
	// accounts is nil when saved accounts are unavailable.
	accounts *auth.AccountService
	host     service.HostEnvironment
}

// newProvider returns a Provider with its own copy of profile. accounts is
// nil when saved accounts are unavailable.
func newProvider(
	projectPreparer service.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accounts *auth.AccountService,
	host service.HostEnvironment,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
		accounts:              accounts,
		host:                  host,
	}
}

// ID returns service.ProviderClaude.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderClaude
}

// Parser returns a stream-json Parser for req.
func (p *Provider) Parser(req service.RunRequest) service.LineParser {
	return NewParser(req)
}

// Run runs one Claude Code turn or native context operation for req, streaming
// events to emit, and blocks until the CLI exits. A saved account runs in its
// own isolated home. A missing resume session or fork checkpoint returns
// service.ErrSessionNotFound or service.ErrNativeCheckpointUnavailable. After a
// successful run, a login the CLI refreshed is synced back from the container
// and offered to the account service.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	if req.NativeCheckpoint != "" && (!req.Fork || req.ResumeID == "") {
		return fmt.Errorf("Claude native checkpoint requires a source session and fork")
	}
	if req.NativeCheckpoint != "" {
		req.TrackInputAcceptance = true
	}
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
			run, err = newAccountRun(req, saved, p.host)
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
		req.Provider = service.ProviderClaude
	}

	target, binary, err := p.prepareCommand(ctx, req, emit, run)
	if err != nil {
		return err
	}
	containerName := target.ContainerName()
	if req.RequireAccountHome {
		if err := harnessruntime.VerifyAccountSession(ctx, req.Provider, req.ResumeID, containerName, run.hostHome, run.containerHome); err != nil {
			return err
		}
	}
	args, cleanup, err := p.runArgs(ctx, target, req)
	if err != nil {
		return err
	}
	if cleanup != nil {
		defer cleanup()
	}
	missingSession := false
	missingCheckpoint := false
	inputStarted := false
	runEmit := func(event service.Event) {
		switch event.Type {
		case service.EventInputAccepted, service.EventAssistantTextDelta, service.EventToolStarted, service.EventReasoningDelta:
			inputStarted = true
		}
		if req.ResumeID != "" && event.Type == service.EventRunFailed && isMissingSessionMessage(event.Message, req.ResumeID) {
			missingSession = true
		}
		if event.Type == service.EventRunFailed && isUnavailableCheckpointMessage(event.Message, req.NativeCheckpoint) {
			missingCheckpoint = true
		}
		emit(event)
	}
	opts := harnessruntime.ProcessOptions{Name: "claude", LogID: req.ConversationID, Provider: req.Provider, ConversationID: req.ConversationID}
	if req.ExportsContext() {
		err = exportClaudeContext(ctx, target, binary, req, args, runEmit, opts)
	} else {
		cmd := target.Command(ctx, binary, args...)
		cmd.Stdin = strings.NewReader(req.Prompt)
		err = harnessruntime.RunProcess(ctx, cmd, p.Parser(req), runEmit, opts)
	}
	if !inputStarted && (missingCheckpoint || isUnavailableCheckpointMessage(harnessruntime.ErrorStderr(err), req.NativeCheckpoint)) {
		return fmt.Errorf("%w: Claude cannot fork at the selected message", service.ErrNativeCheckpointUnavailable)
	}
	if !inputStarted && req.ResumeID != "" && (missingSession || isMissingSessionMessage(harnessruntime.ErrorStderr(err), req.ResumeID)) {
		return fmt.Errorf("%w: Claude cannot resume the selected session", service.ErrSessionNotFound)
	}
	// An isolated account run refreshes only its private home. Pull that exact
	// home back from a project container, then offer it to the matching vault
	// record without changing another chat's credential files.
	if run != nil {
		credentialTouched := err == nil && containerName == ""
		if err == nil && containerName != "" && p.credentialCollector != nil {
			syncCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
			if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, run.credentials); syncErr != nil {
				log.Printf("claude[%s] sync isolated auth from %s: %v", req.ConversationID, containerName, syncErr)
			}
			cancel()
			credentialTouched = true
		}
		if credentialTouched {
			credential, readErr := run.hostCredential()
			if readErr != nil {
				log.Printf("claude[%s] read isolated account login: %v", req.ConversationID, readErr)
			} else {
				captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
				if captureErr := p.accounts.CaptureRunCredential(captureCtx, run.saved, credential); captureErr != nil {
					log.Printf("claude[%s] keep isolated account login after run: %v", req.ConversationID, captureErr)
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
		if syncErr := p.credentialCollector.SyncFromContainer(syncCtx, containerName, p.profile.Credentials); syncErr != nil {
			log.Printf("claude[%s] sync auth from %s: %v", req.ConversationID, containerName, syncErr)
		}
		// Check the host login even when the copy failed: one of the two
		// files may already have been replaced.
		hostLoginTouched = true
	}
	// A login copied back from a project container is untrusted: the account
	// service saves it only once it validates as the active account.
	if hostLoginTouched && p.accounts != nil {
		captureCtx, cancel := context.WithTimeout(context.Background(), p.credentialSyncTimeout)
		defer cancel()
		if captureErr := p.accounts.CaptureAfterRun(captureCtx); captureErr != nil {
			log.Printf("claude[%s] keep account login after run: %v", req.ConversationID, captureErr)
		}
	}
	return err
}

// Keep recovery narrow: authentication/tool/model errors mentioning a missing
// resource must not silently launch a new native session.
func isMissingSessionMessage(message, sessionID string) bool {
	return sessionID != "" && strings.Contains(message, "No conversation found with session ID: "+sessionID)
}

// isUnavailableCheckpointMessage reports whether a CLI error says it cannot
// resume at checkpoint: the message is unknown, or the CLI does not support
// --resume-session-at.
func isUnavailableCheckpointMessage(message, checkpoint string) bool {
	if checkpoint == "" {
		return false
	}
	if strings.Contains(message, "No message found with message.uuid of: "+checkpoint) {
		return true
	}
	// Older CLIs reject an unsupported flag before launching the run. Never
	// retry by dropping just the boundary: that would restore discarded turns.
	return strings.Contains(message, "unknown option '--resume-session-at")
}

// Capabilities asks the CLI on the requested host or container for its model
// catalog and effort choices. When the catalog cannot be read it returns the
// built-in models with an error; other gaps only set a Warning.
func (p *Provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	// Effort and model commands are independent local CLI probes. Run them in
	// parallel so detecting Ultracode does not add another startup delay to the
	// first uncached catalog request.
	effortDone := make(chan effortDiscoveryResult, 1)
	go func() {
		options, err := queryEffortOptions(ctx, req, p.host)
		effortDone <- effortDiscoveryResult{options: options, err: err}
	}()
	catalog, fullyResolved, catalogErr := queryModelCatalog(ctx, req, p.host)
	effortResult := <-effortDone
	reasoning, effortErr := effortResult.options, effortResult.err
	if effortErr != nil || len(reasoning) == 0 {
		reasoning = queryHelpEffortOptions(ctx, req, p.host)
	}
	if catalogErr != nil {
		caps := buildCapabilities(fallbackModelCatalog(), reasoning)
		caps.Warning = "Claude model catalog could not be read from the CLI"
		return caps, fmt.Errorf("claude capability discovery: %w", catalogErr)
	}

	caps := buildCapabilities(catalog, reasoning)
	if effortErr != nil || len(reasoning) == 0 {
		caps.Warning = "Claude effort levels could not be read from the CLI"
	}
	if !fullyResolved {
		caps.Warning = "Some Claude model versions could not be resolved by the CLI"
	}
	return caps, nil
}

// args returns the CLI arguments for req: headless stream-json output, the
// permission mode (or no tools and settings for a context operation), model,
// effort, Fast mode, resume and fork options, and the project instructions.
func (p *Provider) args(req service.RunRequest) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--include-partial-messages",
		"--verbose",
	}
	if req.ExportsContext() {
		args = append(args, "--tools", "", "--strict-mcp-config", "--setting-sources", "")
	} else if req.Mode == service.RunModePlan {
		args = append(args, "--permission-mode", string(service.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	if model := normalizeModelSelection(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := reasoningEffortArg(req.Preferences.ReasoningEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.Preferences.ServiceTier == service.ServiceTier(fastServiceTier) {
		args = append(args, "--settings", `{"fastMode":true}`)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume", req.ResumeID)
		if req.Fork {
			args = append(args, "--fork-session")
			if req.NativeCheckpoint != "" {
				// Match the Agent SDK's equals-form so a cursor can never be
				// interpreted as a separate CLI option.
				args = append(args, "--resume-session-at="+req.NativeCheckpoint)
			}
		}
	}
	if req.ProjectID != "" {
		// Project rules can change between turns in the same Claude session.
		args = append(args, "--system-prompt-snapshot", "off")
	}
	if instructions := req.Instructions.Text(); instructions != "" {
		args = append(args, "--append-system-prompt", instructions)
	}
	return args
}

// Use Claude's file flag for instructions that cannot travel in a single exec argument.
func (p *Provider) runArgs(ctx context.Context, target harnessruntime.Target, req service.RunRequest) ([]string, func(), error) {
	instructions := req.Instructions.Text()
	if len(instructions) <= 120<<10 && strings.IndexByte(instructions, 0) < 0 {
		return p.args(req), nil, nil
	}
	dir, err := target.PrivateDir(ctx)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = target.RemovePrivateDir(ctx, dir) }
	path := filepath.Join(dir, "instructions.md")
	write := target.Command(ctx, "sh", "-c", `cat > "$1"`, "write-instructions", path)
	write.Stdin = strings.NewReader(instructions)
	if err := write.Run(); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("write Claude system instructions: %w", err)
	}
	req.Instructions = service.ProjectInstructions{}
	return append(p.args(req), "--append-system-prompt-file", path), cleanup, nil
}

// prepareCommand returns where the run executes and the CLI binary to run.
// Without a project it runs claude on the host in the request's directory;
// with one it prepares the project container, copying in the run account's
// credentials, and runs the profile's binary through lxc exec. An account run
// uses its private CLAUDE_CONFIG_DIR and no inherited API credentials.
func (p *Provider) prepareCommand(ctx context.Context, req service.RunRequest, emit func(service.Event), run *accountRun) (harnessruntime.Target, string, error) {
	var target harnessruntime.Target
	cwd := req.Cwd
	if cwd == "" {
		cwd = p.host.Home
		if cwd == "" {
			cwd = "/root"
		}
	}

	binary := "claude"
	if req.ProjectID != "" && p.projectPreparer != nil {
		binary = p.profile.CLI.Binary
	}
	if req.ProjectID == "" || p.projectPreparer == nil {
		target.Dir = cwd
		// IS_SANDBOX=1 lets `claude --dangerously-skip-permissions` run under
		// uid 0. The box is single-user and the UI is auto-approve.
		env := p.host.Variables()
		if run != nil {
			env = isolatedClaudeAuthEnvFor(env, run.hostHome)
		}
		target.Env = service.WithRuntimeEnvironment(append(env, "IS_SANDBOX=1"), req.RuntimeEnv)
		return target, binary, nil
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
		return target, "", err
	}
	prefixEnvironment := []string{"IS_SANDBOX=1", "HOME=/root"}
	var excludedSecrets []string
	var suffixEnvironment []string
	if run != nil {
		prefixEnvironment = append(prefixEnvironment, "CLAUDE_CONFIG_DIR="+run.containerHome)
		excludedSecrets = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}
		suffixEnvironment = []string{"ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN=", "CLAUDE_CODE_OAUTH_TOKEN="}
		target.Wrap = func(name string, args []string) (string, []string) {
			return "sh", claudeAccountContainerArgs(run.containerHome, name, args)
		}
	}
	target.Container = &harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  prefixEnvironment,
		Secrets:            project.Secrets,
		ExcludedSecrets:    excludedSecrets,
		SuffixEnvironment:  suffixEnvironment,
		RuntimeEnvironment: req.RuntimeEnv,
	}
	return target, binary, nil
}

// CompactionConfig enables native compaction: context limits are detected
// from run events, and compactors rerun the source session through Run.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
		NewCompactor:   compaction.NativeSession(p.Run),
	}
}

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return service.PromptWithHistory(history, prompt)
}

// ReadPlanUsage asks Claude Code for each account's plan limits through the
// get_usage control request its /usage screen is built from. The CLI fetches
// them from claude.ai and refreshes an expired sign-in as a run would. No
// prompt is sent, so a read spends none of the plan.
//
// Saved accounts are read one at a time in private config directories, except
// while a chat runs on one: the chat reports that account's limits itself,
// and a read could refresh the login the chat still uses. The host login is
// read only while no saved account is active, because only then do chats
// without a pinned account run on it, and account changes wait for that read.
func (p *Provider) ReadPlanUsage(ctx context.Context) []service.AccountPlanUsage {
	return planUsageReader{accounts: p.accounts, host: p.host, credentialSyncTimeout: p.credentialSyncTimeout}.read(ctx)
}
