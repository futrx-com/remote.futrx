package tests

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// kimiResumeHint is the line Kimi prints last in print mode, naming the
// session it ran in.
const kimiResumeHint = `{"role":"meta","type":"session.resume_hint","session_id":"recorded-session"}`

// kimiTestHost reads the host environment the way internal/config does at startup,
// so t.Setenv in a test reaches the code under test.
func kimiTestHost() service.HostEnvironment {
	return service.HostEnvironment{
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
		Environ:         os.Environ,
	}
}

// kimiNewProvider builds Kimi's provider from its factory for kimiTestHost,
// the way the application does.
func kimiNewProvider(t *testing.T, deps module.BuildDependencies) service.Provider {
	t.Helper()
	return kimiNewRuntime(t, deps).Lookup(service.ProviderKimi)
}

// kimiNewRuntime builds the runtime of Kimi's factory for kimiTestHost.
func kimiNewRuntime(t *testing.T, deps module.BuildDependencies) *module.Runtime {
	t.Helper()
	factory, err := kimi.NewFactory(kimiTestHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(deps)
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

// kimiFakeBin returns a new folder that comes first on PATH, for fake
// commands.
func kimiFakeBin(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// kimiWriteScript writes an executable sh script named name, running body,
// into dir.
func kimiWriteScript(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o700); err != nil {
		t.Fatal(err)
	}
}

// kimiShellQuote quotes path for sh.
func kimiShellQuote(t *testing.T, path string) string {
	t.Helper()
	if strings.Contains(path, "'") {
		t.Fatalf("cannot quote %q", path)
	}
	return "'" + path + "'"
}

// kimiRecordingCLI is a fake kimi, and a fake lxc for project runs, first on
// PATH. Each records the arguments and environment of its last run and prints
// kimiResumeHint.
type kimiRecordingCLI struct{ dir string }

// kimiInstallRecordingCLI puts a kimiRecordingCLI first on PATH.
func kimiInstallRecordingCLI(t *testing.T) kimiRecordingCLI {
	t.Helper()
	dir := kimiFakeBin(t)
	for _, name := range []string{"kimi", "lxc"} {
		record := kimiShellQuote(t, filepath.Join(dir, name))
		kimiWriteScript(t, dir, name, `printf '%s\0' "$@" > `+record+`.args
env > `+record+`.env
echo '`+kimiResumeHint+`'
`)
	}
	return kimiRecordingCLI{dir: dir}
}

// args returns the arguments the fake name last ran with, and whether it ran
// at all.
func (c kimiRecordingCLI) args(t *testing.T, name string) ([]string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(c.dir, name+".args"))
	if os.IsNotExist(err) {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00"), true
}

// env returns the environment the fake name last ran with.
func (c kimiRecordingCLI) env(t *testing.T, name string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(c.dir, name+".env"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(string(data), "\n")
}

// kimiFakeProjects resolves every project ID to project, with secrets.
type kimiFakeProjects struct {
	project service.Project
	secrets []service.ProjectSecret
}

func (f kimiFakeProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f kimiFakeProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f kimiFakeProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

// kimiFakeContainers provisions nothing in a project container. It records
// the runtime assets a run pushes and the credentials a run copies back.
type kimiFakeContainers struct {
	assets kimiFakeAssets
	synced kimiFakeCredentials
}

// dependencies returns the container ports backed by c.
func (c *kimiFakeContainers) dependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           kimiFakeCLIInstaller{},
		Credentials:   &c.synced,
		Workspace:     kimiFakeWorkspace{},
		RuntimeAssets: &c.assets,
		Lifecycle:     kimiFakeWorkspace{},
	}
}

// kimiFakeCLIInstaller reports the CLI as installed.
type kimiFakeCLIInstaller struct{}

func (kimiFakeCLIInstaller) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

// kimiFakeCredentials records each credential spec copied into a container,
// in seeded, and back from one, in specs.
type kimiFakeCredentials struct{ seeded, specs []provisioning.CredentialSpec }

// Ensure records the spec copied in.
func (c *kimiFakeCredentials) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	c.seeded = append(c.seeded, spec)
	return nil
}

func (c *kimiFakeCredentials) SyncFromContainer(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	c.specs = append(c.specs, spec)
	return nil
}

// kimiFakeAssets records the runtime assets pushed into a container.
type kimiFakeAssets struct{ pushed []provisioning.RuntimeAsset }

func (a *kimiFakeAssets) Ensure(_ context.Context, _ string, assets []provisioning.RuntimeAsset) error {
	a.pushed = append(a.pushed, assets...)
	return nil
}

// kimiFakeWorkspace links no skills and leaves autostart alone.
type kimiFakeWorkspace struct{}

func (kimiFakeWorkspace) EnsureSkillLinks(context.Context, string) error { return nil }

func (kimiFakeWorkspace) EnsureBootAutostart(context.Context, string) error { return nil }

// kimiRequireArgPair fails unless first is directly followed by second in
// args.
func kimiRequireArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}
