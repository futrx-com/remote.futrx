package antigravity

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Provider is the Antigravity harness integration. It runs turns with the
// `agy` CLI on the host or in a project container and discovers agy's models.
// It uses only agy's own sign-in; saved accounts are not supported.
type Provider struct {
	accountAuthorizer auth.AccountAuthorizer
	projectPreparer   service.ProjectPreparer
	binary            string
	host              service.HostEnvironment
}

// newProvider returns a Provider with the given dependencies; binary is the
// agy executable run inside project containers.
func newProvider(projectPreparer service.ProjectPreparer, binary string, accountAuthorizer auth.AccountAuthorizer, host service.HostEnvironment) *Provider {
	return &Provider{projectPreparer: projectPreparer, binary: binary, accountAuthorizer: accountAuthorizer, host: host}
}

// ID returns service.ProviderAntigravity.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderAntigravity
}

// Parser returns the parser for the run req: the stream-json parser for
// tracked runs, otherwise the plain-text parser.
func (p *Provider) Parser(req service.RunRequest) service.LineParser {
	if req.TrackInputAcceptance {
		return newStreamParser(req)
	}
	return NewParser(req)
}

// Run runs one agy turn for req and blocks until it ends, reporting progress
// through emit. The caller must be allowed to use the host login (checked
// before and after preparation); saved accounts fail with
// auth.ErrAccountNotFound, and a forked chat starts fresh. Tracked runs use
// agy's stream-json protocol and return service.ErrContextLimit on a context
// overflow. Other runs stream plain text: a failure emits EventRunFailed with
// the output tail or a sign-in hint and returns service.ErrRunFailed, a
// cancelled run returns nil, and a new chat's conversation id is found by
// comparing agy's conversation folders before and after the run.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	if err := auth.RequireAccountUse(ctx, p.accountAuthorizer, service.ProviderAntigravity, ""); err != nil {
		return err
	}
	if strings.TrimSpace(req.AccountID) != "" {
		return auth.ErrAccountNotFound
	}
	if emit == nil {
		emit = func(service.Event) {}
	}
	if req.Provider == "" {
		req.Provider = service.ProviderAntigravity
	}
	// agy has no fork primitive; a forked chat simply starts fresh.
	if req.Fork {
		req.ResumeID = ""
	}

	cmd, containerName, err := p.buildCmd(ctx, req, p.args(req), emit)
	if err != nil {
		return err
	}

	if err := auth.RequireAccountUse(ctx, p.accountAuthorizer, service.ProviderAntigravity, ""); err != nil {
		return err
	}
	if req.TrackInputAcceptance {
		err := harnessruntime.RunProcess(ctx, cmd, p.Parser(req), emit, harnessruntime.ProcessOptions{
			Name: "agy", LogID: req.ConversationID, Provider: req.Provider, ConversationID: req.ConversationID,
		})
		if err != nil && compaction.LimitDiagnostic(harnessruntime.ErrorStderr(err)) {
			return service.ErrContextLimit
		}
		return err
	}
	store := conversationStore{containerName: containerName, home: p.host.Home}
	var before map[string]struct{}
	if req.ResumeID == "" {
		before = store.list(ctx)
	}

	output, runErr := streamPrintRun(ctx, cmd, req, emit)
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil
	}
	if runErr != nil {
		message := fmt.Sprintf("agy run failed: %v", runErr)
		if tail := strings.TrimSpace(output); tail != "" {
			message = fmt.Sprintf("%s; output: %s", message, tail)
		}
		if isSignInError(output) {
			message = signInHint
		}
		emit(service.Event{
			T:              time.Now().UnixMilli(),
			Type:           service.EventRunFailed,
			Provider:       service.ProviderAntigravity,
			ConversationID: req.ConversationID,
			Message:        message,
		})
		return service.ErrRunFailed
	}

	if req.ResumeID == "" {
		if id := store.newConversation(ctx, before); id != "" {
			emit(service.Event{
				T:              time.Now().UnixMilli(),
				Type:           service.EventSessionUpdated,
				Provider:       service.ProviderAntigravity,
				ConversationID: req.ConversationID,
				SessionID:      id,
			})
		}
	}
	// agy print mode reports no tokens and no price, so the completion event
	// carries the model alone; cost is recorded as unknown downstream.
	emit(service.Event{
		T:              time.Now().UnixMilli(),
		Type:           service.EventRunCompleted,
		Provider:       service.ProviderAntigravity,
		ConversationID: req.ConversationID,
		Usage:          service.Usage{Model: req.Model}.Raw(),
	})
	return nil
}

// isSignInError reports whether agy output looks like an authentication
// failure: it mentions signing in, being signed out, not being authenticated,
// or authentication being required, in any case.
func isSignInError(output string) bool {
	lowered := strings.ToLower(output)
	return strings.Contains(lowered, "sign in") || strings.Contains(lowered, "signed out") ||
		strings.Contains(lowered, "not authenticated") || strings.Contains(lowered, "authentication required")
}

// Capabilities reads agy's models from `agy models` and its effort and mode
// choices from `agy --help`, on the host or in the container named by req. If
// both fail it returns the fallback catalog with a warning and the error. If
// only `agy models` fails, usually because agy is not signed in, it returns
// the help-based catalog marked as fallback with sign-in guidance, plus that
// error.
func (p *Provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	environment := []string{"HOME=" + containerAgentHome}

	modelsCmd := harnessruntime.NewCapabilityCommand(ctx, req, p.host, environment, "agy", "models")
	modelsOutput, modelsErr := modelsCmd.CombinedOutput()
	helpCmd := harnessruntime.NewCapabilityCommand(ctx, req, p.host, environment, "agy", "--help")
	helpOutput, helpErr := helpCmd.CombinedOutput()

	if modelsErr != nil && helpErr != nil {
		caps := fallbackCapabilities()
		caps.Warning = "Antigravity capabilities could not be read from the CLI"
		return caps, fmt.Errorf("antigravity capability discovery: models: %v; help: %w", modelsErr, helpErr)
	}
	caps := parseCLIOutputCatalog(string(modelsOutput), string(helpOutput))
	if modelsErr != nil {
		caps.Source = service.CapabilitySourceFallback
		caps.Warning = "Sign in to Antigravity in this project to load its model catalog"
		caps.UnavailableReason = "Antigravity is not signed in on the host."
		if req.ContainerName != "" {
			caps.UnavailableReason = "Sign in to Antigravity in this project's Terminal application, then refresh models."
		}
		return caps, modelsErr
	}
	return caps, nil
}

// args returns the agy arguments for req: --print with the prompt, or for
// tracked runs stream-json input and output; the print timeout; Plan mode or
// else --dangerously-skip-permissions; and the model, mapped effort, and
// --conversation to resume when set.
func (p *Provider) args(req service.RunRequest) []string {
	// agy takes the prompt via --print (positional value). Default mode disables
	// interactive permission prompts for headless execution. Plan uses agy's
	// native mode and deliberately omits that bypass.
	args := []string{"--print", req.Prompt, "--print-timeout", printTimeout}
	if req.TrackInputAcceptance {
		args = []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", printTimeout}
	}
	if req.Mode == service.RunModePlan {
		args = append(args, "--mode", string(service.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	if model := strings.TrimSpace(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := effortFlag(req.Preferences.ReasoningEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.ResumeID != "" {
		args = append(args, "--conversation", req.ResumeID)
	}
	return args
}

// buildCmd returns the agy command for req with args, and the project
// container's name ("" on the host). A host run uses agy from PATH in req.Cwd
// (or the home folder) with the host environment. A project run first prepares
// the project container, installing the project rule and reporting progress
// through emit, then runs the profile's binary there with the project's
// secrets. Tracked runs get the prompt on stdin.
func (p *Provider) buildCmd(
	ctx context.Context,
	req service.RunRequest,
	args []string,
	emit func(service.Event),
) (*exec.Cmd, string, error) {
	cwd := req.Cwd
	if cwd == "" {
		cwd = p.host.Home
		if cwd == "" {
			cwd = "/root"
		}
	}

	if req.ProjectID == "" || p.projectPreparer == nil {
		cmd := exec.CommandContext(ctx, "agy", args...)
		cmd.Dir = cwd
		cmd.Env = service.WithRuntimeEnvironment(p.host.Variables(), req.RuntimeEnv)
		setStreamInput(cmd, req)
		return cmd, "", nil
	}

	project, err := p.projectPreparer.Prepare(ctx, service.ProjectPreparationRequest{
		ProjectID:        service.ProjectID(req.ProjectID),
		ConversationID:   req.ConversationID,
		InstructionAsset: projectRule(req.Instructions.Platform),
	}, emit)
	if err != nil {
		return nil, "", err
	}
	cmd := harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=" + containerAgentHome},
		Secrets:            project.Secrets,
		RuntimeEnvironment: req.RuntimeEnv,
		Binary:             p.binary,
		Arguments:          args,
	})
	setStreamInput(cmd, req)
	return cmd, project.ContainerName, nil
}

// CompactionConfig tells the compaction service how Antigravity takes part:
// context limits are detected from native diagnostics, but agy has no native
// compactor, so it only receives compacted context.
func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
	}
}

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return service.PromptWithHistory(history, prompt)
}
