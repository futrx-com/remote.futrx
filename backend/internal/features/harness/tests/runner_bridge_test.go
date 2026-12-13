package tests

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// runnerBridgeAdapter is runnerLineAdapter with a manifest the bridge can run: an
// external sign-in, a CLI named runnerFakeCLI, and a capability probe.
type runnerBridgeAdapter struct {
	runnerLineAdapter
}

// runnerPolicy allows or denies every check.
type runnerPolicy struct{ allow bool }

// runnerFakeCLI is the command the bridged harness runs.
const runnerFakeCLI = "acme-fake-cli"

// Manifest describes the fake CLI.
func (runnerBridgeAdapter) Manifest() adapter.Manifest {
	return adapter.Manifest{
		ID: "acme", Label: "Acme",
		Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Binary: runnerFakeCLI, PackageName: "@acme/cli", Version: "1.0.0", InstallMode: provisioning.InstallWithNPM,
			InstallTimeout: time.Minute, WaitTimeout: time.Minute,
		},
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true},
			Turns:    adapter.TurnFeatures{BackgroundJobs: true},
			Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID: "account", Label: "Acme account", Kind: adapter.AuthExternal,
			Instructions: "Run `acme` in the Terminal and sign in.",
		}}},
		Home:   adapter.Home{Dir: ".acme"},
		Input:  adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsInstructions, Folders: []adapter.SkillFolder{{Root: adapter.SkillRootWorkspace, Path: ".acme/skills"}}},
		PersistentState: []provisioning.PersistentDirectory{
			{Device: "acme-home", HostDirectory: "acme", ContainerPath: "/root/.acme"},
		},
	}
}

// Launch passes the resume ID; the prompt goes on stdin.
func (runnerBridgeAdapter) Launch(run adapter.Run, _ adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if run.Request.ResumeID != "" {
		return adapter.LaunchSpec{Args: []string{"--resume", run.Request.ResumeID}}, nil
	}
	return adapter.LaunchSpec{}, nil
}

// Capabilities lists one model per line of `models`, or falls back.
func (runnerBridgeAdapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	output, err := login.Machine.Output(ctx, "models")
	if err != nil {
		return service.Capabilities{
			Source: service.CapabilitySourceFallback, Warning: "models unavailable",
			Models: []service.ModelCapability{{ID: "acme-default", Label: "Acme"}},
		}, err
	}
	caps := service.Capabilities{Source: service.CapabilitySourceLive}
	for _, id := range strings.Fields(string(output)) {
		caps.Models = append(caps.Models, service.ModelCapability{ID: id, Label: id})
	}
	return caps, nil
}

// Require allows or denies.
func (p runnerPolicy) Require(context.Context, rbac.Check) error {
	if p.allow {
		return nil
	}
	return rbac.ErrDenied
}

// runnerInstallFakeCLI puts a runnerFakeCLI running script on PATH and returns a file
// that exists once the CLI has started.
func runnerInstallFakeCLI(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	content := "#!/bin/sh\ntouch '" + started + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(bin, runnerFakeCLI), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return started
}

// runnerBridgedProvider builds the bridged harness through a catalog, as the
// platform does, with an authorizer that allows or denies every check.
func runnerBridgedProvider(t *testing.T, harness adapter.RemoteHarnessAdapter, allow bool) (service.Provider, module.Factory) {
	t.Helper()
	factory, err := runner.NewFactory(harness, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatalf("runner.NewFactory() = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatalf("NewCatalog() = %v", err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: allow}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	return runtime.Lookup("acme"), factory
}

// run runs one host turn of prompt and returns its events and error.
func runnerRun(t *testing.T, provider service.Provider, req service.RunRequest) ([]service.Event, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")), 10*time.Second)
	defer cancel()
	req.Provider, req.ConversationID, req.Cwd = "acme", "chat", t.TempDir()
	var events []service.Event
	err := provider.Run(ctx, req, func(event service.Event) { events = append(events, event) })
	if ctx.Err() != nil {
		t.Fatalf("Run hung: %v", ctx.Err())
	}
	return events, err
}

// runnerEventTypes returns the type of each event.
func runnerEventTypes(events []service.Event) []service.EventType {
	var out []service.EventType
	for _, event := range events {
		out = append(out, event.Type)
	}
	return out
}

// TestNewFactoryMapsTheManifest checks the descriptor and profile the bridge
// derives from a manifest.
func TestRunnerNewFactoryMapsTheManifest(t *testing.T) {
	_, factory := runnerBridgedProvider(t, runnerBridgeAdapter{}, true)
	descriptor := factory.Descriptor()
	if descriptor.ID != "acme" || descriptor.Auth != module.AuthExternal ||
		descriptor.AuthInstructions != "Run `acme` in the Terminal and sign in." ||
		!slices.Equal(descriptor.ExecutionScopes, []module.ExecutionScope{module.ScopeHost, module.ScopeProject}) ||
		!descriptor.Features.Sessions.Resume || descriptor.Features.Skills != module.SkillsInstructions ||
		descriptor.Features.StreamingPresentation != module.StreamingBlocks || !descriptor.Features.ApplicationTools {
		t.Fatalf("descriptor = %+v", descriptor)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	profiles := catalog.Profiles()
	if len(profiles) != 1 {
		t.Fatalf("profiles = %+v", profiles)
	}
	profile := profiles[0]
	if profile.ID != "acme" || profile.CLI.Binary != runnerFakeCLI || profile.CLI.Name != "acme" || profile.Credentials.Name != "acme" ||
		len(profile.PersistentState) != 1 || profile.WorkspaceSkills == nil || profile.WorkspaceSkills.WorkspaceHome != "/workspace/.acme" {
		t.Fatalf("profile = %+v", profile)
	}
}

// TestBridgedProviderRunsAHostTurn checks a host turn from the request to
// the chat's events: the prompt reaches the CLI, the session ID and text are
// reported, and the run completes.
func TestRunnerBridgedProviderRunsAHostTurn(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "session:s1"; echo "text:you said $prompt"; echo done`)
	provider, _ := runnerBridgedProvider(t, runnerBridgeAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	want := []service.EventType{service.EventSessionUpdated, service.EventAssistantTextDelta, service.EventRunCompleted}
	if !slices.Equal(runnerEventTypes(events), want) {
		t.Fatalf("events = %q, want %q", runnerEventTypes(events), want)
	}
	if events[0].SessionID != "s1" || events[1].Text != "you said hello" || events[1].Provider != "acme" || events[1].ConversationID != "chat" {
		t.Fatalf("events = %+v", events)
	}
}

// TestBridgedProviderReportsFailures checks a CLI that is not signed in, and
// a plan-mode run on a harness without plan mode.
func TestRunnerBridgedProviderReportsFailures(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "text:starting"; echo "error: please log in" >&2; exit 1`)
	provider, _ := runnerBridgedProvider(t, runnerBridgeAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if !errors.Is(err, service.ErrRunFailed) || !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("Run() = %v, want ErrRunFailed and ErrNotSignedIn", err)
	}
	last := events[len(events)-1]
	if last.Type != service.EventRunFailed || !strings.Contains(last.Message, "Run `acme` in the Terminal") {
		t.Fatalf("last event = %+v, want a failure telling the user how to sign in", last)
	}
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "plan", Mode: service.RunModePlan}); !errors.Is(err, runner.ErrPlanModeUnsupported) {
		t.Fatalf("Run(plan) = %v, want runner.ErrPlanModeUnsupported", err)
	}
}

// TestBridgedProviderRefusesBeforeStarting checks that a caller without
// access is refused before the CLI starts.
func TestRunnerBridgedProviderRefusesBeforeStarting(t *testing.T) {
	started := runnerInstallFakeCLI(t, `read prompt; echo done`)
	provider, _ := runnerBridgedProvider(t, runnerBridgeAdapter{}, false)
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("Run() = %v, want ErrDenied", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started before the run was refused")
	}
}

// TestBridgedProviderCapabilitiesAndHandoffs checks capabilities through a
// Machine, their fallback without the CLI, history input, and compaction.
func TestRunnerBridgedProviderCapabilitiesAndHandoffs(t *testing.T) {
	runnerInstallFakeCLI(t, `printf 'acme-1\nacme-2\n'`)
	provider, _ := runnerBridgedProvider(t, runnerBridgeAdapter{}, true)
	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil || caps.Provider != "acme" || len(caps.Models) != 2 {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	t.Setenv("PATH", t.TempDir())
	caps, err = provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err == nil || caps.Source != service.CapabilitySourceFallback || caps.Provider != "acme" {
		t.Fatalf("Capabilities() without the CLI = %+v, %v", caps, err)
	}
	if _, ok := provider.(service.HistoryInputAdapter); !ok {
		t.Fatal("the bridged provider takes no history")
	}
	integration, ok := provider.(compaction.Integration)
	if !ok || integration.CompactionConfig().NewCompactor != nil {
		t.Fatal("the bridged provider must declare compaction, without a compactor it does not claim")
	}
}

// runnerTempFileAdapter passes its instructions in a temporary file.
type runnerTempFileAdapter struct {
	runnerBridgeAdapter
	seenTempDir *string
}

// runnerExportingAdapter exports its session for handoffs.
type runnerExportingAdapter struct {
	runnerBridgeAdapter
}

// runnerAssetAdapter places a launch asset, which a host run cannot take.
type runnerAssetAdapter struct {
	runnerBridgeAdapter
}

// Launch writes the instructions to a temporary file and names it.
func (a runnerTempFileAdapter) Launch(_ adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	*a.seenTempDir = at.TempDir
	return adapter.LaunchSpec{
		Args:      []string{filepath.Join(at.TempDir, "instructions.md")},
		TempFiles: []adapter.TempFile{{Name: "instructions.md", Content: []byte("be brief")}},
	}, nil
}

// Manifest claims native compaction.
func (runnerExportingAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Features.Handoff.NativeCompaction = true
	return manifest
}

// ExportContext returns the session's items from its home.
func (runnerExportingAdapter) ExportContext(_ context.Context, req service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	return adapter.ContextExport{Items: json.RawMessage(`[{"session":"` + req.ResumeID + `","home":"` + login.Machine.Home() + `"}]`)}, nil
}

// Launch places an asset.
func (runnerAssetAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{Assets: []provisioning.RuntimeAsset{
		{Path: "/root/.acme/rules.md", HashPath: "/root/.acme/.rules.sha256", Content: []byte("rules")},
	}}, nil
}

// TestBridgedProviderWritesAndRemovesTempFiles checks that a run's temporary
// files exist while the CLI runs and are gone afterwards.
func TestRunnerBridgedProviderWritesAndRemovesTempFiles(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "text:$(cat "$1")"; echo done`)
	var tempDir string
	provider, _ := runnerBridgedProvider(t, runnerTempFileAdapter{seenTempDir: &tempDir}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if len(events) < 1 || events[0].Text != "be brief" {
		t.Fatalf("events = %+v, want the CLI to read its instructions file", events)
	}
	if !strings.HasPrefix(tempDir, "/tmp/remote-run-") {
		t.Fatalf("temp dir = %q", tempDir)
	}
	if _, err := os.Stat(tempDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the run's temporary folder is still there: %v", err)
	}
}

// TestBridgedProviderExportsContext checks that a context operation goes to
// the adapter's ContextExporter, with a Machine in the run's home, instead
// of starting the CLI.
func TestRunnerBridgedProviderExportsContext(t *testing.T) {
	started := runnerInstallFakeCLI(t, `echo done`)
	provider, _ := runnerBridgedProvider(t, runnerExportingAdapter{}, true)
	if provider.(compaction.Integration).CompactionConfig().NewCompactor == nil {
		t.Fatal("native compaction is claimed but no compactor is configured")
	}
	events, err := runnerRun(t, provider, service.RunRequest{ContextOperation: service.ReadContext, ResumeID: "s1", Fork: true})
	if err != nil {
		t.Fatalf("Run(read context) = %v", err)
	}
	if got := runnerEventTypes(events); !slices.Equal(got, []service.EventType{service.EventNativeContext, service.EventRunCompleted}) {
		t.Fatalf("events = %q", got)
	}
	if !strings.Contains(string(events[0].Data), `"session":"s1"`) || !strings.Contains(string(events[0].Data), "/.acme") {
		t.Fatalf("exported context = %s", events[0].Data)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("an export started the CLI")
	}
}

// TestBridgedProviderRefusesHostAssets checks that launch assets, which only
// a project container takes, fail a host run before the CLI starts.
func TestRunnerBridgedProviderRefusesHostAssets(t *testing.T) {
	started := runnerInstallFakeCLI(t, `echo done`)
	provider, _ := runnerBridgedProvider(t, runnerAssetAdapter{}, true)
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, runner.ErrAssetsNeedProject) {
		t.Fatalf("Run() = %v, want runner.ErrAssetsNeedProject", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started despite the refused assets")
	}
}

// runnerProgramAdapter starts its CLI through `sh`, as a CLI that takes its
// prompt only as an argument does for one too large for exec; with
// badProgram it names a path instead of a command.
type runnerProgramAdapter struct {
	runnerBridgeAdapter
	badProgram bool
}

// runnerLimitAdapter recognizes a full context window on stderr.
type runnerLimitAdapter struct {
	runnerBridgeAdapter
}

// runnerWorkDirAdapter exports the folder its export Machine starts in.
type runnerWorkDirAdapter struct {
	runnerExportingAdapter
}

// Launch runs the binary through sh with an extra argument.
func (a runnerProgramAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	program := "sh"
	if a.badProgram {
		program = "/bin/sh"
	}
	return adapter.LaunchSpec{Program: program, Args: []string{"-c", `exec "$0" "$@"`, runnerFakeCLI, "through-sh"}}, nil
}

// ClassifyFailure maps a full context window to service.ErrContextLimit.
func (runnerLimitAdapter) ClassifyFailure(failure adapter.Failure) error {
	if strings.Contains(failure.Stderr, "context window exceeded") {
		return service.ErrContextLimit
	}
	return nil
}

// ExportContext returns the Machine's work folder.
func (runnerWorkDirAdapter) ExportContext(_ context.Context, _ service.RunRequest, login adapter.Login) (adapter.ContextExport, error) {
	items, err := json.Marshal([]string{login.Machine.WorkDir()})
	return adapter.ContextExport{Items: items}, err
}

// TestRunnerBridgedProviderRunsTheLaunchProgram checks that a launch
// program starts in place of the binary, and that it must be a plain
// command name.
func TestRunnerBridgedProviderRunsTheLaunchProgram(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "text:$1 $prompt"; echo done`)
	provider, _ := runnerBridgedProvider(t, runnerProgramAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil || len(events) == 0 || events[0].Text != "through-sh hello" {
		t.Fatalf("Run() = %+v, %v", events, err)
	}
	provider, _ = runnerBridgedProvider(t, runnerProgramAdapter{badProgram: true}, true)
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, adapter.ErrInvalidManifest) {
		t.Fatalf("Run(program path) = %v, want ErrInvalidManifest", err)
	}
}

// TestRunnerBridgedProviderMarksAFullContext checks that a failure because
// the context window is full is marked as one, so a handoff can retry with
// less history.
func TestRunnerBridgedProviderMarksAFullContext(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "error: context window exceeded" >&2; exit 1`)
	provider, _ := runnerBridgedProvider(t, runnerLimitAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if !errors.Is(err, service.ErrContextLimit) || !errors.Is(err, service.ErrRunFailed) {
		t.Fatalf("Run() = %v, want ErrContextLimit and ErrRunFailed", err)
	}
	last := events[len(events)-1]
	if last.Type != service.EventRunFailed || last.Subtype != "context_limit" || !compaction.NativeLimit(last) {
		t.Fatalf("last event = %+v, want a context-limit failure", last)
	}
}

// TestRunnerBridgedProviderExportsFromTheResolvedFolder checks that an
// export's Machine starts in the run's folder with its links resolved, as
// the CLI recorded it.
func TestRunnerBridgedProviderExportsFromTheResolvedFolder(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	provider, _ := runnerBridgedProvider(t, runnerWorkDirAdapter{}, true)
	var exported json.RawMessage
	err = provider.Run(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")), service.RunRequest{
		Provider: "acme", ConversationID: "chat", Cwd: link, ContextOperation: service.ReadContext, ResumeID: "s1", Fork: true,
	}, func(event service.Event) {
		if event.Type == service.EventNativeContext {
			exported = event.Data
		}
	})
	if err != nil || string(exported) != `["`+resolved+`"]` {
		t.Fatalf("exported %s, %v; want the folder %s", exported, err, resolved)
	}
}
