package kimi

import (
	"context"
	"fmt"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// Provider is the Kimi Code harness integration. It runs turns with the `kimi`
// CLI on the host or in a project container, discovers Kimi's models, and
// exports native context for compaction. It uses only the host's Kimi login;
// saved accounts are not supported.
type Provider struct {
	accountAuthorizer     auth.AccountAuthorizer
	projectPreparer       service.ProjectPreparer
	credentialCollector   provisioning.CredentialCollector
	profile               provisioning.Profile
	credentialSyncTimeout time.Duration
	host                  service.HostEnvironment
}

// newProvider returns a Provider with the given dependencies. It keeps its own
// copy of profile, whose credential spec says which credentials to collect
// from project containers after a run.
func newProvider(
	projectPreparer service.ProjectPreparer,
	credentialCollector provisioning.CredentialCollector,
	profile provisioning.Profile,
	credentialSyncTimeout time.Duration,
	accountAuthorizer auth.AccountAuthorizer,
	host service.HostEnvironment,
) *Provider {
	return &Provider{
		projectPreparer:       projectPreparer,
		accountAuthorizer:     accountAuthorizer,
		credentialCollector:   credentialCollector,
		profile:               profile.Clone(),
		credentialSyncTimeout: credentialSyncTimeout,
		host:                  host,
	}
}

// ID returns service.ProviderKimi.
func (p *Provider) ID() service.ProviderID {
	return service.ProviderKimi
}

// Parser returns a new parser for the stream-json output of the run req.
func (p *Provider) Parser(req service.RunRequest) service.LineParser {
	return NewParser(req)
}

// Run runs one Kimi turn for req through the shared turn runner and blocks
// until it ends, reporting progress through emit. Kimi runs only on the
// default host login (runtime.DefaultLoginAccess): saved accounts fail with
// auth.ErrAccountNotFound and a resume that requires an isolated account home
// with service.ErrUnverifiedSession. Plan mode fails with errHeadlessPlanMode.
// A context operation exports native context through ACP; any other request
// runs `kimi -p`, holding back run completion until the process exits
// cleanly. A forked chat without a context operation starts a fresh session.
// A context overflow returns service.ErrContextLimit. After a successful
// container run, credentials Kimi may have refreshed in the container are
// copied back to the host; a failure there is only logged.
func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	return harnessruntime.RunTurn(ctx, harnessruntime.TurnSpec{
		Provider: service.ProviderKimi,
		Access:   harnessruntime.DefaultLoginAccess(service.ProviderKimi, p.accountAuthorizer),
		Prepare:  p.prepare,
		Execute:  p.execute,
		WriteBack: &harnessruntime.CredentialWriteBack{
			Collector:       p.credentialCollector,
			Timeout:         p.credentialSyncTimeout,
			HostCredentials: p.profile.Credentials,
		},
	}, req, emit)
}

// prepare refuses Plan mode, which needs Kimi's interactive terminal, starts a
// forked chat fresh unless it exports context, and prepares the host or
// project target Kimi runs in.
func (p *Provider) prepare(ctx context.Context, turn *harnessruntime.Turn) error {
	if turn.Request.Mode == service.RunModePlan {
		return errHeadlessPlanMode
	}
	// ACP forks the current head for compaction. Ordinary branch recovery
	// needs a historical turn cursor, which Kimi does not expose.
	if turn.Request.Fork && !turn.Request.ExportsContext() {
		turn.Request.ResumeID = ""
	}
	target, binary, err := p.prepareCommand(ctx, turn.Request, turn.Emit)
	if err != nil {
		return err
	}
	turn.Target, turn.Binary = target, binary
	return nil
}

// execute runs one prepared Kimi turn. A context operation exports native
// context through ACP; any other request runs `kimi -p`, holding back run
// completion until the process exits cleanly. A context overflow returns
// service.ErrContextLimit.
func (p *Provider) execute(ctx context.Context, turn *harnessruntime.Turn) error {
	req, emit := turn.Request, turn.Emit
	var err error
	if req.ExportsContext() {
		var result []byte
		result, err = exportKimiContext(ctx, turn.Target, turn.Binary, req)
		if err != nil {
			err = fmt.Errorf("Kimi did not complete its native compaction export: %w", err)
		}
		if err == nil {
			emit(service.Event{Type: service.EventNativeContext, Data: result})
			emit(service.Event{Type: service.EventRunCompleted})
		}
	} else {
		cmd := kimiPrintCommand(ctx, turn.Target, turn.Binary, req, p.args(req))
		// A resume hint identifies the session even if Kimi exits with a context
		// error. Only a successful exit confirms the completion inferred from it.
		var completion *service.Event
		err = harnessruntime.RunProcess(ctx, cmd, p.Parser(req), func(event service.Event) {
			if event.Type == service.EventRunCompleted {
				completion = &event
				return
			}
			emit(event)
		}, harnessruntime.ProcessOptions{
			Name:           "kimi",
			LogID:          req.ConversationID,
			Provider:       service.ProviderKimi,
			ConversationID: req.ConversationID,
		})
		if completion != nil && err == nil && ctx.Err() == nil {
			emit(*completion)
		}
	}
	if err != nil && kimiContextOverflow(harnessruntime.ErrorStderr(err)) {
		return service.ErrContextLimit
	}
	return err
}

// kimiContextOverflow reports whether Kimi's stderr says the prompt exceeded
// the model's context window: its first line is an APIContextOverflowError
// from a failed prompt or compaction, or a generic context-limit diagnostic.
func kimiContextOverflow(stderr string) bool {
	line, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	diagnostic, ok := strings.CutPrefix(line, "error: failed to run prompt: ")
	diagnostic = strings.TrimPrefix(diagnostic, "compaction.failed: ")
	return (ok && strings.HasPrefix(diagnostic, "APIContextOverflowError:")) || compaction.LimitDiagnostic(line)
}

// Capabilities reads Kimi's model catalog from `kimi provider list --json` and
// its default model from `kimi provider list`, on the host or in the container
// named by req. If the catalog cannot be read or decoded it returns the
// fallback catalog with a warning and the error; a failed default lookup only
// adds a warning.
func (p *Provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	kimiHome := containerKimiHome
	if req.ContainerName == "" {
		kimiHome = kimiHomeDir(p.host)
	}
	modelsCmd := harnessruntime.NewCapabilityCommand(
		ctx,
		req,
		p.host,
		[]string{"HOME=/root", "KIMI_CODE_HOME=" + kimiHome},
		"kimi",
		"provider",
		"list",
		"--json",
	)
	modelsOutput, modelsErr := modelsCmd.Output()
	defaultsCmd := harnessruntime.NewCapabilityCommand(
		ctx,
		req,
		p.host,
		[]string{"HOME=/root", "KIMI_CODE_HOME=" + kimiHome},
		"kimi",
		"provider",
		"list",
	)
	defaultsOutput, defaultsErr := defaultsCmd.Output()

	if modelsErr != nil {
		caps := fallbackCapabilities()
		caps.Warning = "Kimi capabilities could not be read from the CLI"
		return caps, fmt.Errorf("kimi capability discovery: models: %w", modelsErr)
	}
	caps, err := parseProviderCatalog(modelsOutput, string(defaultsOutput))
	if err != nil {
		fallback := fallbackCapabilities()
		fallback.Warning = "Kimi returned an unreadable provider catalog"
		return fallback, err
	}
	if defaultsErr != nil {
		caps.Warning = "Some Kimi capability defaults could not be read from the CLI"
	}
	return caps, nil
}

// args returns the `kimi -p` arguments for req: the prompt, stream-json
// output, the model if it is safe, and --session to resume, or for a new
// project chat with platform instructions, --agent-file with Remote's project
// agent. The prompt stays second because kimiPrintCommand relies on it.
func (p *Provider) args(req service.RunRequest) []string {
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if model := normalizeKimiModel(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if req.ResumeID != "" {
		args = append(args, "--session", req.ResumeID)
	} else if req.ProjectID != "" && req.Instructions.Platform != "" {
		args = append(args, "--agent-file", projectAgentPath)
	}
	return args
}

// prepareCommand returns where and with which binary the run executes. A host
// run gets req.Cwd (or the home folder) and the host environment with
// KIMI_CODE_HOME. A project run first prepares the project container,
// installing the project agent and reporting progress through emit, and gets
// a container target with the project's secrets.
func (p *Provider) prepareCommand(ctx context.Context, req service.RunRequest, emit func(service.Event)) (harnessruntime.Target, string, error) {
	var target harnessruntime.Target
	cwd := req.Cwd
	if cwd == "" {
		cwd = p.host.Home
		if cwd == "" {
			cwd = "/root"
		}
	}

	binary := "kimi"
	if req.ProjectID != "" && p.projectPreparer != nil {
		binary = p.profile.CLI.Binary
	}
	if req.ProjectID == "" || p.projectPreparer == nil {
		target.Dir = cwd
		target.Env = service.WithRuntimeEnvironment(append(p.host.Variables(), "KIMI_CODE_HOME="+kimiHomeDir(p.host)), req.RuntimeEnv)
		return target, binary, nil
	}

	project, err := p.projectPreparer.Prepare(ctx, service.ProjectPreparationRequest{
		ProjectID:        service.ProjectID(req.ProjectID),
		ConversationID:   req.ConversationID,
		InstructionAsset: projectAgent(req.Instructions.Platform),
	}, emit)
	if err != nil {
		return target, "", err
	}
	target.Container = &harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=/root", "KIMI_CODE_HOME=" + containerKimiHome},
		Secrets:            project.Secrets,
		RuntimeEnvironment: req.RuntimeEnv,
	}
	return target, binary, nil
}

// CompactionConfig tells the compaction service how Kimi takes part: context
// limits are detected from native diagnostics, and compaction runs natively
// through Run's context export.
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
