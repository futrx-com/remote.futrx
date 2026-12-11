package runner

import (
	"context"
	"encoding/json"
	"errors"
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

// bridgeAdapter is lineAdapter with a manifest the bridge can run: an
// external sign-in, a CLI named fakeCLI, and a capability probe.
type bridgeAdapter struct {
	lineAdapter
}

// deviceAdapter signs in with a device code, which the bridge cannot run yet.
type deviceAdapter struct {
	bridgeAdapter
}

// policy allows or denies every check.
type policy struct{ allow bool }

// fakeCLI is the command the bridged harness runs.
const fakeCLI = "acme-fake-cli"

// Manifest describes the fake CLI.
func (bridgeAdapter) Manifest() adapter.Manifest {
	return adapter.Manifest{
		ID: "acme", Label: "Acme",
		Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Binary: fakeCLI, PackageName: "@acme/cli", Version: "1.0.0", InstallMode: provisioning.InstallWithNPM,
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
		Skills: adapter.Skills{Invocation: adapter.SkillsInstructions, WorkspaceDir: ".acme"},
		PersistentState: []provisioning.PersistentDirectory{
			{Device: "acme-home", HostDirectory: "acme", ContainerPath: "/root/.acme"},
		},
	}
}

// Launch passes the resume ID; the prompt goes on stdin.
func (bridgeAdapter) Launch(run adapter.Run, _ adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if run.Request.ResumeID != "" {
		return adapter.LaunchSpec{Args: []string{"--resume", run.Request.ResumeID}}, nil
	}
	return adapter.LaunchSpec{}, nil
}

// Capabilities lists one model per line of `models`, or falls back.
func (bridgeAdapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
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

// Manifest signs in with a device code.
func (deviceAdapter) Manifest() adapter.Manifest {
	manifest := bridgeAdapter{}.Manifest()
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "subscription", Label: "Acme", Kind: adapter.AuthDeviceCode, Instructions: "Sign in.",
		Login:       adapter.LoginCommand{Args: []string{"login"}, URLPattern: `https://acme\.example`, CodePattern: `[A-Z]{4}`},
		Credentials: adapter.Credentials{Files: []string{"auth.json"}},
	}}
	return manifest
}

// Require allows or denies.
func (p policy) Require(context.Context, rbac.Check) error {
	if p.allow {
		return nil
	}
	return rbac.ErrDenied
}

// installFakeCLI puts a fakeCLI running script on PATH and returns a file
// that exists once the CLI has started.
func installFakeCLI(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	content := "#!/bin/sh\ntouch '" + started + "'\n" + script + "\n"
	if err := os.WriteFile(filepath.Join(bin, fakeCLI), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return started
}

// bridgedProvider builds the bridged harness through a catalog, as the
// platform does, with an authorizer that allows or denies every check.
func bridgedProvider(t *testing.T, harness adapter.RemoteHarnessAdapter, allow bool) (service.Provider, module.Factory) {
	t.Helper()
	factory, err := NewFactory(harness, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatalf("NewCatalog() = %v", err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: policy{allow: allow}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	return runtime.Lookup("acme"), factory
}

// run runs one host turn of prompt and returns its events and error.
func run(t *testing.T, provider service.Provider, req service.RunRequest) ([]service.Event, error) {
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

// types returns the type of each event.
func types(events []service.Event) []service.EventType {
	var out []service.EventType
	for _, event := range events {
		out = append(out, event.Type)
	}
	return out
}

// TestNewFactoryMapsTheManifest checks the descriptor and profile the bridge
// derives from a manifest.
func TestNewFactoryMapsTheManifest(t *testing.T) {
	_, factory := bridgedProvider(t, bridgeAdapter{}, true)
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
	if profile.ID != "acme" || profile.CLI.Binary != fakeCLI || profile.CLI.Name != "acme" || profile.Credentials.Name != "acme" ||
		len(profile.PersistentState) != 1 || profile.WorkspaceSkills == nil || profile.WorkspaceSkills.WorkspaceHome != "/workspace/.acme" {
		t.Fatalf("profile = %+v", profile)
	}
}

// TestNewFactoryRefusesSignInItCannotRun checks that a device-code harness
// is refused rather than half wired.
func TestNewFactoryRefusesSignInItCannotRun(t *testing.T) {
	if _, err := NewFactory(deviceAdapter{}, service.HostEnvironment{}); !errors.Is(err, ErrUnsupportedSignIn) {
		t.Fatalf("NewFactory(device code) = %v, want ErrUnsupportedSignIn", err)
	}
}

// TestBridgedProviderRunsAHostTurn checks a host turn from the request to
// the chat's events: the prompt reaches the CLI, the session ID and text are
// reported, and the run completes.
func TestBridgedProviderRunsAHostTurn(t *testing.T) {
	installFakeCLI(t, `read prompt; echo "session:s1"; echo "text:you said $prompt"; echo done`)
	provider, _ := bridgedProvider(t, bridgeAdapter{}, true)
	events, err := run(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	want := []service.EventType{service.EventSessionUpdated, service.EventAssistantTextDelta, service.EventRunCompleted}
	if !slices.Equal(types(events), want) {
		t.Fatalf("events = %q, want %q", types(events), want)
	}
	if events[0].SessionID != "s1" || events[1].Text != "you said hello" || events[1].Provider != "acme" || events[1].ConversationID != "chat" {
		t.Fatalf("events = %+v", events)
	}
}

// TestBridgedProviderReportsFailures checks a CLI that is not signed in, and
// a plan-mode run on a harness without plan mode.
func TestBridgedProviderReportsFailures(t *testing.T) {
	installFakeCLI(t, `read prompt; echo "text:starting"; echo "error: please log in" >&2; exit 1`)
	provider, _ := bridgedProvider(t, bridgeAdapter{}, true)
	events, err := run(t, provider, service.RunRequest{Prompt: "hello"})
	if !errors.Is(err, service.ErrRunFailed) || !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("Run() = %v, want ErrRunFailed and ErrNotSignedIn", err)
	}
	last := events[len(events)-1]
	if last.Type != service.EventRunFailed || !strings.Contains(last.Message, "Run `acme` in the Terminal") {
		t.Fatalf("last event = %+v, want a failure telling the user how to sign in", last)
	}
	if _, err := run(t, provider, service.RunRequest{Prompt: "plan", Mode: service.RunModePlan}); !errors.Is(err, ErrPlanModeUnsupported) {
		t.Fatalf("Run(plan) = %v, want ErrPlanModeUnsupported", err)
	}
}

// TestBridgedProviderRefusesBeforeStarting checks that a caller without
// access is refused before the CLI starts.
func TestBridgedProviderRefusesBeforeStarting(t *testing.T) {
	started := installFakeCLI(t, `read prompt; echo done`)
	provider, _ := bridgedProvider(t, bridgeAdapter{}, false)
	if _, err := run(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("Run() = %v, want ErrDenied", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started before the run was refused")
	}
}

// TestBridgedProviderCapabilitiesAndHandoffs checks capabilities through a
// Machine, their fallback without the CLI, history input, and compaction.
func TestBridgedProviderCapabilitiesAndHandoffs(t *testing.T) {
	installFakeCLI(t, `printf 'acme-1\nacme-2\n'`)
	provider, _ := bridgedProvider(t, bridgeAdapter{}, true)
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

// tempFileAdapter passes its instructions in a temporary file.
type tempFileAdapter struct {
	bridgeAdapter
	seenTempDir *string
}

// exportingAdapter exports its session for handoffs.
type exportingAdapter struct {
	bridgeAdapter
}

// assetAdapter places a launch asset, which a host run cannot take.
type assetAdapter struct {
	bridgeAdapter
}

// Launch writes the instructions to a temporary file and names it.
func (a tempFileAdapter) Launch(_ adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	*a.seenTempDir = at.TempDir
	return adapter.LaunchSpec{
		Args:      []string{filepath.Join(at.TempDir, "instructions.md")},
		TempFiles: []adapter.TempFile{{Name: "instructions.md", Content: []byte("be brief")}},
	}, nil
}

// Manifest claims native compaction.
func (exportingAdapter) Manifest() adapter.Manifest {
	manifest := bridgeAdapter{}.Manifest()
	manifest.Features.Handoff.NativeCompaction = true
	return manifest
}

// ExportContext returns the session's items from its home.
func (exportingAdapter) ExportContext(_ context.Context, req service.RunRequest, login adapter.Login) (json.RawMessage, error) {
	return json.RawMessage(`[{"session":"` + req.ResumeID + `","home":"` + login.Machine.Home() + `"}]`), nil
}

// Launch places an asset.
func (assetAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{Assets: []provisioning.RuntimeAsset{
		{Path: "/root/.acme/rules.md", HashPath: "/root/.acme/.rules.sha256", Content: []byte("rules")},
	}}, nil
}

// TestBridgedProviderWritesAndRemovesTempFiles checks that a run's temporary
// files exist while the CLI runs and are gone afterwards.
func TestBridgedProviderWritesAndRemovesTempFiles(t *testing.T) {
	installFakeCLI(t, `read prompt; echo "text:$(cat "$1")"; echo done`)
	var tempDir string
	provider, _ := bridgedProvider(t, tempFileAdapter{seenTempDir: &tempDir}, true)
	events, err := run(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if len(events) < 1 || events[0].Text != "be brief" {
		t.Fatalf("events = %+v, want the CLI to read its instructions file", events)
	}
	if !strings.HasPrefix(tempDir, runTempPrefix) {
		t.Fatalf("temp dir = %q", tempDir)
	}
	if _, err := os.Stat(tempDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the run's temporary folder is still there: %v", err)
	}
}

// TestBridgedProviderExportsContext checks that a context operation goes to
// the adapter's ContextExporter, with a Machine in the run's home, instead
// of starting the CLI.
func TestBridgedProviderExportsContext(t *testing.T) {
	started := installFakeCLI(t, `echo done`)
	provider, _ := bridgedProvider(t, exportingAdapter{}, true)
	if provider.(compaction.Integration).CompactionConfig().NewCompactor == nil {
		t.Fatal("native compaction is claimed but no compactor is configured")
	}
	events, err := run(t, provider, service.RunRequest{ContextOperation: service.ReadContext, ResumeID: "s1", Fork: true})
	if err != nil {
		t.Fatalf("Run(read context) = %v", err)
	}
	if got := types(events); !slices.Equal(got, []service.EventType{service.EventNativeContext, service.EventRunCompleted}) {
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
func TestBridgedProviderRefusesHostAssets(t *testing.T) {
	started := installFakeCLI(t, `echo done`)
	provider, _ := bridgedProvider(t, assetAdapter{}, true)
	if _, err := run(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, ErrAssetsNeedProject) {
		t.Fatalf("Run() = %v, want ErrAssetsNeedProject", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started despite the refused assets")
	}
}
