package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// provider is the service.Provider the bridge builds for one adapter. Each
// turn goes through runtime.RunTurn, which checks access, and then a
// Session; capabilities, history, and compaction come from the adapter.
type provider struct {
	harness  adapter.RemoteHarnessAdapter
	manifest adapter.Manifest
	host     service.HostEnvironment
	projects service.ProjectPreparer
	assets   provisioning.RuntimeAssetProvisioner
	access   harnessruntime.Access
	// binary is the CLI command inside a project container.
	binary string
	// writeBack copies back from a project container a login that runs refresh,
	// or is nil when runs refresh none.
	writeBack *harnessruntime.CredentialWriteBack
	// collector and credentials are what writeBack copies with, and writing
	// lets one run at a time copy the login back.
	collector   provisioning.CredentialCollector
	credentials provisioning.CredentialSpec
	writing     sync.Mutex
}

// turnState carries one turn from preparation to execution.
type turnState struct {
	run     adapter.Run
	spec    adapter.LaunchSpec
	login   adapter.Login
	tempDir string
}

var (
	_ service.Provider            = (*provider)(nil)
	_ service.HistoryInputAdapter = (*provider)(nil)
	_ compaction.Integration      = (*provider)(nil)
)

// newProvider returns the provider of harness, whose manifest is manifest,
// built from deps and the validated profile: its CLI command runs in
// project containers, and its credentials are what a project run copies
// back when the sign-in method's runs refresh the login.
func newProvider(harness adapter.RemoteHarnessAdapter, manifest adapter.Manifest, host service.HostEnvironment, deps module.Dependencies, profile provisioning.Profile) *provider {
	p := &provider{
		harness:     harness,
		manifest:    manifest,
		host:        host,
		projects:    deps.ProjectPreparer,
		assets:      deps.RuntimeAssets,
		access:      harnessruntime.DefaultLoginAccess(manifest.ID, deps.AccountAuthorizer),
		binary:      profile.CLI.Binary,
		collector:   deps.CredentialCollector,
		credentials: profile.Credentials.Clone(),
	}
	if p.method().Credentials.Refreshed && !p.credentials.Empty() {
		p.writeBack = &harnessruntime.CredentialWriteBack{
			Collector:       deps.CredentialCollector,
			Timeout:         deps.CredentialSyncTimeout,
			HostCredentials: p.credentials,
			SyncHost:        p.copyLoginBack,
		}
	}
	return p
}

// ID returns the harness's ID.
func (p *provider) ID() service.ProviderID {
	return p.manifest.ID
}

// Run runs one turn of req and reports its events to emit. A context
// operation calls the adapter's ContextExporter instead of a turn. After a
// successful project run, a login that runs refresh is copied back to the host;
// a failure there is only logged.
func (p *provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
	state := &turnState{}
	return harnessruntime.RunTurn(ctx, harnessruntime.TurnSpec{
		Provider: p.manifest.ID,
		Access:   p.access,
		Prepare: func(ctx context.Context, turn *harnessruntime.Turn) error {
			return p.prepare(ctx, turn, state)
		},
		Execute: func(ctx context.Context, turn *harnessruntime.Turn) error {
			return p.execute(ctx, turn, state)
		},
		WriteBack: p.writeBack,
	}, req, emit)
}

// Capabilities asks the adapter for the catalog of the host or the container
// req names, giving it a Machine there.
func (p *provider) Capabilities(ctx context.Context, req service.CapabilityRequest) (service.Capabilities, error) {
	var machine *Machine
	if strings.TrimSpace(req.ContainerName) == "" {
		// Probes start in the user's home: the CLI home may not exist yet.
		target := harnessruntime.Target{Dir: p.host.Home, Env: p.hostEnvironment(nil)}
		machine = p.machine(target, p.manifest.Install.Binary, p.hostHome(), p.host.Home)
	} else {
		target := harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
			ContainerName: req.ContainerName, PrefixEnvironment: p.containerPrefix(),
		}}
		machine = p.machine(target, p.binary, containerHome(p.manifest), service.ProjectWorkspacePath)
	}
	caps, err := p.harness.Capabilities(ctx, adapter.Login{Method: p.method().ID, Machine: machine})
	if caps.Provider == "" {
		caps.Provider = p.manifest.ID
	}
	return caps, err
}

// HistoryInput uses the adapter's HistoryImporter, or quotes the history in
// the prompt.
func (p *provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	if importer, ok := p.harness.(adapter.HistoryImporter); ok {
		return importer.HistoryInput(history, prompt)
	}
	return service.PromptWithHistory(history, prompt)
}

// CompactionConfig returns the handoff settings the manifest claims.
func (p *provider) CompactionConfig() compaction.Config {
	handoff := p.manifest.Features.Handoff
	config := compaction.Config{IsContextLimit: compaction.NativeLimit, NativeHistoryImport: handoff.NativeHistoryImport}
	if handoff.NativeCompaction {
		config.NewCompactor = compaction.NativeSession(p.Run)
	}
	if handoff.ProbeIncoming {
		config.ProbeIncoming = p.Run
	}
	if source, ok := p.harness.(adapter.TokenizerSource); ok {
		config.Tokenizer = source.Tokenizer
	}
	return config
}

// prepare adapts the request to what the manifest claims, prepares the host
// or project target, and asks the adapter for the launch: the Preparer
// first, then Launch, whose assets and temporary files it places.
func (p *provider) prepare(ctx context.Context, turn *harnessruntime.Turn, state *turnState) error {
	req := &turn.Request
	features := p.manifest.Features
	if req.Mode == service.RunModePlan && !features.Turns.PlanMode {
		return fmt.Errorf("%w: %s", ErrPlanModeUnsupported, p.manifest.ID)
	}
	if req.Fork && !features.Sessions.Fork && !req.ExportsContext() {
		// Without native forks, a forked chat starts a fresh session.
		req.ResumeID = ""
	}
	options, err := p.manifest.Options.Resolve(nil)
	if err != nil {
		return err
	}
	state.run = adapter.Run{Request: *req, Options: options}
	if req.Prompt != "" {
		state.run.Message = adapter.TextMessage(req.Prompt)
	}

	at := adapter.LaunchContext{Method: p.method().ID, TempDir: runTempPrefix + randomSuffix()}
	project := req.ProjectID != "" && p.projects != nil
	if project {
		prepared, err := p.projects.Prepare(ctx, service.ProjectPreparationRequest{
			ProjectID: service.ProjectID(req.ProjectID), ConversationID: req.ConversationID,
		}, turn.Emit)
		if err != nil {
			return err
		}
		turn.Target = harnessruntime.Target{Container: &harnessruntime.ContainerCommandSpec{
			ContainerName:      prepared.ContainerName,
			PrefixEnvironment:  p.containerPrefix(),
			Secrets:            prepared.Secrets,
			ExcludedSecrets:    p.reservedVariables(),
			RuntimeEnvironment: req.RuntimeEnv,
		}}
		turn.Binary = p.binary
		at.Scope, at.WorkDir, at.Home = adapter.ScopeProject, service.ProjectWorkspacePath, containerHome(p.manifest)
	} else {
		cwd := req.Cwd
		if cwd == "" {
			cwd = p.host.Home
		}
		if cwd == "" {
			cwd = containerUserHome
		}
		turn.Target = harnessruntime.Target{Dir: cwd, Env: p.hostEnvironment(req.RuntimeEnv)}
		turn.Binary = p.manifest.Install.Binary
		at.Scope, at.WorkDir, at.Home = adapter.ScopeHost, cwd, p.hostHome()
	}
	if req.ExportsContext() {
		// The CLI records the folder it ran in with its links resolved, so
		// an export looking a session up by folder needs the same path.
		if resolved, err := turn.Target.Resolve(ctx, at.WorkDir); err == nil {
			at.WorkDir = resolved
		}
		state.login = adapter.Login{Method: at.Method, Machine: p.machine(turn.Target, turn.Binary, at.Home, at.WorkDir)}
		return nil
	}
	state.login = adapter.Login{Method: at.Method, Machine: p.machine(turn.Target, turn.Binary, at.Home, at.WorkDir)}

	var assets []provisioning.RuntimeAsset
	if preparer, ok := p.harness.(adapter.Preparer); ok {
		prepared, err := preparer.Prepare(ctx, state.run, state.login)
		if err != nil {
			return err
		}
		state.run, assets = prepared.Run, prepared.Assets
	}
	spec, err := p.harness.Launch(state.run, at)
	if err != nil {
		return err
	}
	if err := spec.Validate(p.manifest, state.run); err != nil {
		return err
	}
	assets = append(assets, spec.Assets...)
	if len(assets) > 0 {
		if !project || p.assets == nil {
			return ErrAssetsNeedProject
		}
		if err := p.assets.Ensure(ctx, turn.Target.Container.ContainerName, assets); err != nil {
			return err
		}
	}
	if turn.Target.Container != nil {
		turn.Target.Container.SuffixEnvironment = append(turn.Target.Container.SuffixEnvironment, spec.Env...)
	} else {
		turn.Target.Env = append(turn.Target.Env, spec.Env...)
	}
	if len(spec.TempFiles) > 0 {
		if err := writeTempFiles(ctx, turn.Target, at.TempDir, spec.TempFiles); err != nil {
			return err
		}
		state.tempDir = at.TempDir
	}
	state.spec = spec
	return nil
}

// execute runs the prepared turn: a context export through the adapter's
// ContextExporter, or the CLI through a Session whose events reach the chat.
// A cancelled request returns nil, as a stopped run is not a failure.
func (p *provider) execute(ctx context.Context, turn *harnessruntime.Turn, state *turnState) error {
	if state.tempDir != "" {
		defer func() { _ = turn.Target.RemovePrivateDir(ctx, state.tempDir) }()
	}
	if turn.Request.ExportsContext() {
		exporter, ok := p.harness.(adapter.ContextExporter)
		if !ok {
			return service.ErrCompactionUnavailable
		}
		items, err := exporter.ExportContext(ctx, turn.Request, state.login)
		if err != nil {
			return err
		}
		turn.Emit(service.Event{Type: service.EventNativeContext, Data: items, Provider: p.manifest.ID})
		turn.Emit(service.Event{Type: service.EventRunCompleted, Provider: p.manifest.ID})
		return nil
	}
	events := newTranslator(turn.Emit, p.manifest.ID, turn.Request.ConversationID, p.method().Instructions)
	program := turn.Binary
	if state.spec.Program != "" {
		program = state.spec.Program
	}
	session, err := Start(ctx, turn.Target.Command(ctx, program, state.spec.Args...), p.harness, state.run, events.update)
	if err != nil {
		return err
	}
	outcome, runErr := session.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return events.finish(outcome, runErr)
}

// copyLoginBack copies the login a project run in container refreshed back
// to the host, one run at a time, so two runs ending together never mix
// their files.
func (p *provider) copyLoginBack(ctx context.Context, container string) error {
	p.writing.Lock()
	defer p.writing.Unlock()
	return p.collector.SyncFromContainer(ctx, container, p.credentials)
}

// machine returns the Machine of target running binary with the CLI home
// home, starting in workDir, which refuses the variables the platform owns.
func (p *provider) machine(target harnessruntime.Target, binary, home, workDir string) *Machine {
	machine := NewMachine(target, binary, home, workDir)
	machine.reserved = p.reservedVariables()
	return machine
}

// method returns the first sign-in method, the one runs use, or none.
func (p *provider) method() adapter.SignInMethod {
	if len(p.manifest.Auth.Methods) == 0 {
		return adapter.SignInMethod{}
	}
	return p.manifest.Auth.Methods[0]
}

// hostHome returns the CLI home on the host.
func (p *provider) hostHome() string {
	return hostCLIHome(p.manifest, p.host)
}

// hostEnvironment returns the server's environment for a host run: the
// sign-in method's stripped variables removed, the home variable and the
// method's credential variables set, and runtime values added.
func (p *provider) hostEnvironment(runtime map[string]string) []string {
	return service.WithRuntimeEnvironment(cliEnvironment(p.host.Variables(), p.manifest, p.method(), p.host), runtime)
}

// containerPrefix returns the variables every container command starts with:
// HOME, the home variable when the manifest has one, and the sign-in
// method's credential variables.
func (p *provider) containerPrefix() []string {
	prefix := []string{"HOME=" + containerUserHome}
	if p.manifest.Home.EnvVar != "" {
		prefix = append(prefix, p.manifest.Home.EnvVar+"="+containerHome(p.manifest))
	}
	return append(prefix, p.method().Credentials.Env...)
}

// reservedVariables returns the project secrets a container run must not
// receive: HOME, the home variable, and the sign-in method's stripped and
// credential variables.
func (p *provider) reservedVariables() []string {
	reserved := append([]string{"HOME"}, p.method().Credentials.StripEnv...)
	if p.manifest.Home.EnvVar != "" {
		reserved = append(reserved, p.manifest.Home.EnvVar)
	}
	for _, entry := range p.method().Credentials.Env {
		name, _, _ := strings.Cut(entry, "=")
		reserved = append(reserved, name)
	}
	return reserved
}

// writeTempFiles creates dir, readable only by its owner, on target and
// writes files into it.
func writeTempFiles(ctx context.Context, target harnessruntime.Target, dir string, files []adapter.TempFile) error {
	if target.Container == nil {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		for _, file := range files {
			if err := os.WriteFile(filepath.Join(dir, file.Name), file.Content, 0o600); err != nil {
				return err
			}
		}
		return nil
	}
	if err := target.Command(ctx, "sh", "-c", `umask 077 && mkdir -p -- "$1"`, "mkdir-run", dir).Run(); err != nil {
		return fmt.Errorf("create run folder: %w", err)
	}
	for _, file := range files {
		write := target.Command(ctx, "sh", "-c", `umask 077 && cat > "$1"`, "write-run-file", filepath.Join(dir, file.Name))
		write.Stdin = strings.NewReader(string(file.Content))
		if err := write.Run(); err != nil {
			return fmt.Errorf("write run file %s: %w", file.Name, err)
		}
	}
	return nil
}

// randomSuffix returns 16 random hex characters for a run folder's name.
func randomSuffix() string {
	var buffer [8]byte
	_, _ = rand.Read(buffer[:])
	return hex.EncodeToString(buffer[:])
}
