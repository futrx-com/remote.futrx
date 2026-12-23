package tests

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// fakeRunner records the lxc invocations an installer makes, so a test can
// assert on what it did (and, more importantly, on what it did not do).
type fakeRunner struct {
	// running is the set of containers `lxc info` should report as up.
	running     map[string]bool
	missingUnit bool
	calls       [][]string
	stdinBodies []string
	stdinErr    error
	// pushed holds what `lxc file push` published, keyed by
	// container+destination path.
	pushed map[string]string
}

// fakeHostTools records the host tools an installer asked for.
type fakeHostTools struct {
	calls int
	got   []service.HostTool
	err   error
}

// newFakeRunner reports the named containers as running.
func newFakeRunner(running ...string) *fakeRunner {
	set := map[string]bool{}
	for _, name := range running {
		set[name] = true
	}
	return &fakeRunner{running: set, pushed: map[string]string{}}
}

// Available reports that lxc is installed.
func (f *fakeRunner) Available() bool { return true }

// Run records a command and answers info, exec, and file push.
func (f *fakeRunner) Run(_ context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	switch {
	case len(args) >= 2 && args[0] == "info":
		if f.running[args[1]] {
			return "Name: " + args[1] + "\nStatus: RUNNING\n", nil
		}
		return "Error: Instance not found", fmt.Errorf("exit status 1")
	case len(args) >= 1 && args[0] == "exec":
		if f.missingUnit && strings.Contains(strings.Join(args, " "), "test -f /etc/systemd/system/fixture.service") {
			return "", fmt.Errorf("exit status 1")
		}
		// waitNetwork probes for connectivity; report it immediately.
		return "ok", nil
	case len(args) == 5 && args[0] == "file" && args[1] == "push":
		// The source is a temporary file that only exists during the call.
		contents, err := os.ReadFile(args[3])
		if err != nil {
			return "", err
		}
		f.pushed[args[4]] = string(contents)
	}
	return "", nil
}

// RunStdin records a command and what it was piped.
func (f *fakeRunner) RunStdin(_ context.Context, stdin io.Reader, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	if stdin != nil {
		body, _ := io.ReadAll(stdin)
		f.stdinBodies = append(f.stdinBodies, string(body))
	}
	return "", f.stdinErr
}

// commands returns each recorded invocation as one space-joined string.
func (f *fakeRunner) commands() []string {
	out := make([]string, 0, len(f.calls))
	for _, call := range f.calls {
		out = append(out, strings.Join(call, " "))
	}
	return out
}

// any reports whether a recorded command satisfies predicate.
func (f *fakeRunner) any(predicate func(string) bool) bool {
	for _, cmd := range f.commands() {
		if predicate(cmd) {
			return true
		}
	}
	return false
}

// hasPrefix reports whether a recorded command starts with prefix.
func (f *fakeRunner) hasPrefix(prefix string) bool {
	return f.any(func(cmd string) bool { return strings.HasPrefix(cmd, prefix) })
}

// contains reports whether a recorded command contains fragment.
func (f *fakeRunner) contains(fragment string) bool {
	return f.any(func(cmd string) bool { return strings.Contains(cmd, fragment) })
}

// scriptEnv returns the --env values the install script was run with.
func (f *fakeRunner) scriptEnv() map[string]string {
	env := map[string]string{}
	for _, call := range f.calls {
		joined := strings.Join(call, " ")
		if !strings.HasPrefix(joined, "exec ") || !strings.HasSuffix(joined, "-- bash -s") {
			continue
		}
		for i := 0; i+1 < len(call); i++ {
			if call[i] == "--env" {
				key, value, _ := strings.Cut(call[i+1], "=")
				env[key] = value
			}
		}
	}
	return env
}

// Ensure records the request and answers with err.
func (f *fakeHostTools) Ensure(_ context.Context, tools []service.HostTool) error {
	f.calls++
	f.got = tools
	return f.err
}

// newTestInstaller builds an installer over runner and catalog. Without
// tools it installs host tools for real, beneath a temporary data directory.
func newTestInstaller(t *testing.T, runner containerinstall.Runner, catalog *service.Catalog, tools containerinstall.HostTools) *containerinstall.Installer {
	t.Helper()
	if tools == nil {
		tools = hosttools.New(t.TempDir(), hosttools.NewDownloader(http.DefaultClient, applications.HostToolDownloadIdleTimeout))
	}
	return containerinstall.New(runner, catalog, tools)
}

// testInstaller builds an installer over runner and the fixture catalog.
func testInstaller(t *testing.T, runner *fakeRunner) *containerinstall.Installer {
	t.Helper()
	return newTestInstaller(t, runner, testRegistry(t), nil)
}

// hostToolSpec is the portless fixture as the catalog loads it, so the
// declaration under test is the one an application actually ships.
func hostToolSpec(t *testing.T, catalog *service.Catalog, env map[string]string) service.InstallSpec {
	t.Helper()
	application, ok := catalog.Get(fixturePortless)
	if !ok {
		t.Fatal("missing the portless fixture application")
	}
	return service.InstallSpec{
		Application: application,
		Instance:    applications.Instance{ApplicationID: application.ID, Scope: applications.ScopeProject, ContainerName: "project", Env: env},
	}
}

// A host tool is a precondition, not a side effect: the guest installer must
// not run until it is present, and it must be repaired on every start.
func TestInstallAndStartPrepareDeclaredHostTools(t *testing.T) {
	runner := newFakeRunner("project")
	catalog := testRegistry(t)
	tools := &fakeHostTools{}
	in := newTestInstaller(t, runner, catalog, tools)
	spec := hostToolSpec(t, catalog, nil)

	tools.err = errors.New("host install failed")
	if err := in.Install(context.Background(), spec); err == nil {
		t.Fatal("ignored a host tool failure")
	}
	if len(runner.calls) != 0 {
		t.Fatal("ran the guest installer after the host tool failed")
	}

	tools.err = nil
	if err := in.Start(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if tools.calls != 2 {
		t.Fatalf("host tool ensured %d times, want start to repair it too", tools.calls)
	}
	if want := spec.Application.HostTools; !reflect.DeepEqual(tools.got, want) {
		t.Errorf("ensured %+v, want the application's own declaration %+v", tools.got, want)
	}
	// The host tool is the server's dependency, not the container's: nothing
	// about it may be installed through lxc.
	if runner.contains("apt-get") || runner.contains("fixture-backup") {
		t.Error("host tool commands ran through LXC")
	}
}

// An application with no host tools must not reach the tool installer at all, so a
// Remote host that installs only ordinary applications downloads nothing.
func TestInstallSkipsHostToolsWhenNoneAreDeclared(t *testing.T) {
	runner := newFakeRunner("my-project")
	tools := &fakeHostTools{err: errors.New("must not be called")}
	in := newTestInstaller(t, runner, testRegistry(t), tools)

	if err := in.Install(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatal(err)
	}
	if tools.calls != 0 {
		t.Errorf("ensured host tools %d times for an application that declares none", tools.calls)
	}
}

// A dedicated container is found by name before anything is done to it, so an
// install whose container name is empty must stop before reaching LXD.
func TestContainerStateRejectsAnEmptyNameWithoutCallingLXD(t *testing.T) {
	runner := newFakeRunner()
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), serviceSpec(applications.ScopeGlobal, "")); err == nil || !strings.Contains(err.Error(), "container name is required") {
		t.Fatalf("error = %v, want a missing container name error", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("empty name reached LXD: %v", runner.calls)
	}
}

// cancelledInstallRunner is a runner whose install script runs until its
// context ends, printing some output first.
type cancelledInstallRunner struct{ *fakeRunner }

// RunStdin waits for the context to end, then fails with partial output.
func (r *cancelledInstallRunner) RunStdin(ctx context.Context, _ io.Reader, _ ...string) (string, error) {
	<-ctx.Done()
	return "partial build output", errors.New("exit status 143")
}

func TestInstallDeadlineReportsCancellation(t *testing.T) {
	runner := &cancelledInstallRunner{newFakeRunner("project")}
	installer := newTestInstaller(t, runner, testRegistry(t), nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	err := installer.Install(ctx, serviceSpec(applications.ScopeProject, "project"))
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "partial build output") {
		t.Fatalf("cancellation lost its deadline or build output: %v", err)
	}
}

// serviceSpec is the fixture service application, used throughout: it has an install script the
// registry can hand the installer, and a port to proxy.
func serviceSpec(scope applications.Scope, container string) service.InstallSpec {
	return service.InstallSpec{
		Application: service.Application{
			ID:      fixtureService,
			Name:    "Fixture Service",
			Install: "infra/install.sh",
			Service: &service.ApplicationService{
				Name: "fixture", Command: []string{"/usr/local/bin/fixture", "--port", "{{internalPort}}"},
			},
			Port: service.Port{Internal: 3306, DefaultExternal: 3306},
		},
		Instance: applications.Instance{
			ID:            "abc123",
			ApplicationID: fixtureService,
			Scope:         scope,
			ContainerName: container,
			DeviceName:    "app-abc123",
			InternalPort:  3306,
			ExternalPort:  3307,
			BindAddress:   "127.0.0.1",
			Protocol:      applications.ProtocolTCP,
		},
	}
}

func TestManifestServiceRendersStandardUnitAndEncodedEnvironment(t *testing.T) {
	spec := serviceSpec(applications.ScopeProject, "my-project")
	spec.Application.Service = &service.ApplicationService{
		Name:        "fixture",
		Description: "Fixture Service",
		Command:     []string{"/usr/local/bin/fixture", "serve", "--port", "{{internalPort}}"},
		User:        "nobody",
		Group:       "nogroup",
		Restart:     "on-failure",
		RestartSec:  2,
		Environment: []service.ServiceEnvironment{
			{Key: "FIXTURE_SECRET_B64", FromEnv: "FIXTURE_SECRET", Encoding: "base64"},
		},
		Hardening: service.ServiceHardening{
			NoNewPrivileges: true,
			PrivateTmp:      true,
			ProtectHome:     true,
			ProtectSystem:   "strict",
		},
	}
	spec.Instance.Env = map[string]string{"FIXTURE_SECRET": "line one\nline two='$value'"}

	runner := newFakeRunner("my-project")
	if err := testInstaller(t, runner).Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}

	environment := runner.pushed["my-project/etc/remote/applications/fixture/environment"]
	wantEnvironment := "FIXTURE_SECRET_B64=" + base64.StdEncoding.EncodeToString([]byte(spec.Instance.Env["FIXTURE_SECRET"])) + "\n"
	if environment != wantEnvironment {
		t.Fatalf("environment = %q, want %q", environment, wantEnvironment)
	}

	unit := runner.pushed["my-project/etc/systemd/system/fixture.service"]
	for _, fragment := range []string{
		"Description=Fixture Service",
		"EnvironmentFile=/etc/remote/applications/fixture/environment",
		`ExecStart="/usr/local/bin/fixture" "serve" "--port" "3306"`,
		"Restart=on-failure",
		"RestartSec=2s",
		"User=nobody",
		"Group=nogroup",
		"NoNewPrivileges=true",
		"PrivateTmp=true",
		"ProtectHome=true",
		"ProtectSystem=strict",
		"WantedBy=multi-user.target",
	} {
		if !strings.Contains(unit, fragment) {
			t.Errorf("unit does not contain %q:\n%s", fragment, unit)
		}
	}
}

func TestInstallMaterializesAndStartsTheManifestService(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("install: %v", err)
	}

	for _, command := range []string{
		"file push --mode=600",
		"file push --mode=644",
		"systemctl daemon-reload",
		"systemctl enable fixture",
		"systemctl restart fixture",
	} {
		if !runner.contains(command) {
			t.Errorf("install did not run %q:\n%s", command, strings.Join(runner.commands(), "\n"))
		}
	}
}

func TestStartReinstallsStoppedServiceAfterProjectContainerReplacement(t *testing.T) {
	runner := newFakeRunner("my-project")
	runner.missingUnit = true
	installer := testInstaller(t, runner)
	spec := serviceSpec(applications.ScopeProject, "my-project")
	if err := installer.Start(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	if !runner.contains("bash -s") || !runner.contains("systemctl restart fixture") {
		t.Fatalf("missing service was not reinstalled: %v", runner.commands())
	}
}

func TestInstallSupportsAServiceWithNoCustomInstaller(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)
	spec := serviceSpec(applications.ScopeProject, "my-project")
	spec.Application.Install = ""
	spec.Application.Container = nil

	if err := installer.Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}
	if runner.contains("bash -s") {
		t.Errorf("service-only application ran a custom installer:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("systemctl restart fixture") {
		t.Errorf("manifest service was not started:\n%s", strings.Join(runner.commands(), "\n"))
	}
}

func TestInstallScriptEnvironmentCarriesManifestMetadata(t *testing.T) {
	spec := serviceSpec(applications.ScopeProject, "my-project")
	spec.Application.Version = "4.5.6"
	spec.Instance.Env = map[string]string{
		"CUSTOM":             "value",
		"APP_APPLICATION_ID": "forged",
	}
	runner := newFakeRunner("my-project")
	if err := testInstaller(t, runner).Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}
	env := runner.scriptEnv()
	for key, want := range map[string]string{
		"APP_APPLICATION_ID":      fixtureService,
		"APP_APPLICATION_NAME":    "Fixture Service",
		"APP_APPLICATION_VERSION": "4.5.6",
		"APP_SERVICE":             "fixture",
		"APP_INTERNAL_PORT":       "3306",
		"CUSTOM":                  "value",
	} {
		if env[key] != want {
			t.Errorf("%s = %q, want %q", key, env[key], want)
		}
	}
}

// A project-scope service installs into the project's own container. Launching
// a second container for it would double the memory cost of every app and put
// it off the project's filesystem, so this asserts no container is created.
func TestInstallProjectScopeUsesTheProjectContainer(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("install: %v", err)
	}

	for _, forbidden := range []string{"launch", "init", "copy", "create"} {
		if runner.hasPrefix(forbidden + " ") {
			t.Errorf("project install ran %q; it must reuse the project container:\n%s",
				forbidden, strings.Join(runner.commands(), "\n"))
		}
	}
	if !runner.contains("exec my-project") {
		t.Errorf("want the install script to run inside my-project, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("bash -s") {
		t.Error("want the install script to be piped into bash -s")
	}
	if !runner.hasPrefix("config device add my-project app-abc123 proxy") {
		t.Errorf("want a proxy device on the project container, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

// portlessInfrastructureSpec describes a real container and install script,
// but no device name, ports, or proxy.
func portlessInfrastructureSpec(container string) service.InstallSpec {
	return service.InstallSpec{
		Application: service.Application{
			ID:      fixturePortless,
			Name:    "Fixture Portless",
			Install: "infra/install.sh",
			Service: &service.ApplicationService{
				Name: "fixture-portless", Command: []string{"/usr/local/bin/fixture-portless"},
			},
		},
		Instance: applications.Instance{
			ID:            "abc123",
			ApplicationID: fixturePortless,
			Scope:         applications.ScopeProject,
			ContainerName: container,
		},
	}
}

// Portless infrastructure provisions software into the project container but
// exposes nothing. Creating a proxy would claim a host port for no listener.
func TestInstallPortlessInfrastructureRunsTheScriptButAddsNoProxy(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), portlessInfrastructureSpec("my-project")); err != nil {
		t.Fatalf("install: %v", err)
	}

	if !runner.contains("exec my-project") || !runner.contains("bash -s") {
		t.Errorf("want the install script to run inside my-project, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
	if runner.contains("proxy") {
		t.Errorf("portless infrastructure must not add a proxy device:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
	for _, forbidden := range []string{"launch", "init", "copy", "create"} {
		if runner.hasPrefix(forbidden + " ") {
			t.Errorf("portless infrastructure ran %q; it must reuse the project container:\n%s",
				forbidden, strings.Join(runner.commands(), "\n"))
		}
	}
}

// Stopping project-scoped infrastructure stops its unit and leaves the project
// container running.
func TestStopPortlessInfrastructureStopsOnlyTheUnit(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Stop(context.Background(), portlessInfrastructureSpec("my-project")); err != nil {
		t.Fatalf("stop: %v", err)
	}

	if !runner.contains("systemctl stop fixture-portless") {
		t.Errorf("want the unit stopped, got:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if runner.hasPrefix("stop ") {
		t.Errorf("stopping project infrastructure must not stop the project container:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

func TestInstallGlobalScopeLaunchesADedicatedContainer(t *testing.T) {
	runner := newFakeRunner() // nothing running: the container does not exist yet
	installer := testInstaller(t, runner)
	spec := serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")

	if err := installer.Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}

	if !runner.hasPrefix("launch " + applications.DefaultContainerBase + " futrx-app-abc123") {
		t.Errorf("want a dedicated container launched from %s, got:\n%s",
			applications.DefaultContainerBase, strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("exec futrx-app-abc123") {
		t.Error("want the install script to run inside the dedicated container")
	}
	if !runner.hasPrefix("config device add futrx-app-abc123 app-abc123 proxy") {
		t.Error("want a proxy device on the dedicated container")
	}
}

func TestInstallGlobalScopeHonoursTheApplicationBase(t *testing.T) {
	runner := newFakeRunner()
	installer := testInstaller(t, runner)
	spec := serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")
	spec.Application.Base = "applications:debian/12"

	if err := installer.Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !runner.hasPrefix("launch applications:debian/12 futrx-app-abc123") {
		t.Errorf("want the application's own base used, got:\n%s", strings.Join(runner.commands(), "\n"))
	}
}

// Reinstall/start re-runs the script; an already-running container must not be
// launched a second time.
func TestInstallGlobalScopeReusesARunningContainer(t *testing.T) {
	runner := newFakeRunner("futrx-app-abc123")
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")); err != nil {
		t.Fatalf("install: %v", err)
	}
	if runner.hasPrefix("launch ") {
		t.Errorf("want the running container reused, got:\n%s", strings.Join(runner.commands(), "\n"))
	}
}

// Stopping a project app must not stop the project's container — the user is
// probably still working in it.
func TestStopProjectScopeStopsOnlyTheService(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Stop(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if runner.hasPrefix("stop ") {
		t.Errorf("project stop must not stop the container, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("systemctl stop fixture") {
		t.Errorf("want the systemd unit stopped, got:\n%s", strings.Join(runner.commands(), "\n"))
	}
}

func TestStopGlobalScopeStopsTheDedicatedContainer(t *testing.T) {
	runner := newFakeRunner("futrx-app-abc123")
	installer := testInstaller(t, runner)

	if err := installer.Stop(context.Background(), serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if !runner.hasPrefix("stop --force futrx-app-abc123") {
		t.Errorf("want the dedicated container stopped, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

// Uninstalling a project app must never delete the project's container.
func TestUninstallProjectScopeKeepsTheProjectContainer(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Uninstall(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if runner.hasPrefix("delete ") {
		t.Fatalf("project uninstall must not delete the container, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
	if !runner.hasPrefix("config device remove my-project app-abc123") {
		t.Error("want the proxy device removed")
	}
	if !runner.contains("disable-service /etc/systemd/system/fixture.service fixture") {
		t.Error("want the systemd unit disabled")
	}
	if !runner.contains("rm -f /etc/systemd/system/fixture.service /etc/remote/workspace-idle.d/fixture") ||
		runner.contains("rm -rf /etc/remote/applications/fixture") || !runner.contains("/etc/remote/applications/fixture/environment") {
		t.Error("want Remote-owned service files removed")
	}
}

func TestUninstallProjectRunsDeclaredCleanupBeforeRemovingServiceFiles(t *testing.T) {
	catalog := fixtureCatalog()
	manifest := string(catalog["applications/"+fixtureService+"/application.json"].Data)
	manifest = strings.Replace(manifest, `"version": "1.0.0",`, `"version": "1.0.0", "uninstall": "infra/uninstall.sh",`, 1)
	catalog["applications/"+fixtureService+"/application.json"] = &fstest.MapFile{Data: []byte(manifest)}
	catalog["applications/"+fixtureService+"/infra/uninstall.sh"] = &fstest.MapFile{Data: []byte("echo cleanup\n")}
	registry, err := service.NewCatalog(catalog, nil)
	if err != nil {
		t.Fatal(err)
	}
	runner := newFakeRunner("my-project")
	installer := newTestInstaller(t, runner, registry, nil)
	spec := serviceSpec(applications.ScopeProject, "my-project")
	if err := installer.Uninstall(context.Background(), spec); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if len(runner.stdinBodies) != 1 || runner.stdinBodies[0] != "echo cleanup\n" {
		t.Fatalf("cleanup script sent to container: %q", runner.stdinBodies)
	}
	commands := strings.Join(runner.commands(), "\n")
	if strings.Index(commands, "disable-service /etc/systemd/system/fixture.service fixture") > strings.Index(commands, "bash -s") ||
		strings.Index(commands, "bash -s") > strings.Index(commands, "rm -f /etc/systemd/system/fixture.service") {
		t.Fatalf("wrong teardown order:\n%s", commands)
	}

	runner.stdinErr = fmt.Errorf("cleanup failed")
	if err := installer.Uninstall(context.Background(), spec); err == nil || !strings.Contains(err.Error(), "cleanup failed") {
		t.Fatalf("failed cleanup should keep the instance retryable: %v", err)
	}

	missing := newFakeRunner()
	installer = newTestInstaller(t, missing, registry, nil)
	if err := installer.Uninstall(context.Background(), spec); err != nil {
		t.Fatalf("missing project container has nothing to clean up: %v", err)
	}
	spec.Instance.ManagedSkills = true
	if err := installer.Uninstall(t.Context(), spec); err == nil || !strings.Contains(err.Error(), "restore project container") {
		t.Fatalf("forgot persistent skills in a missing project container: %v", err)
	}
	if len(missing.stdinBodies) != 0 {
		t.Fatal("ran cleanup in a missing project container")
	}
}

func TestUninstallGlobalScopeDeletesTheDedicatedContainer(t *testing.T) {
	runner := newFakeRunner("futrx-app-abc123")
	installer := testInstaller(t, runner)

	if err := installer.Uninstall(context.Background(), serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if !runner.hasPrefix("delete --force futrx-app-abc123") {
		t.Errorf("want the dedicated container deleted, got:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

func TestUninstallFailedGlobalInstallWithoutContainerIsANoop(t *testing.T) {
	runner := newFakeRunner()
	installer := testInstaller(t, runner)

	if err := installer.Uninstall(context.Background(), serviceSpec(applications.ScopeGlobal, "")); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("empty container target reached LXD: %v", runner.commands())
	}
}

// Starting an app is not installing it again. The install script provisions
// software — on Ubuntu that is an apt-get — and paying for it every time
// someone switches an app on makes a start take minutes and gives it a whole
// class of failures that have nothing to do with starting.
func TestStartStartsTheServiceWithoutReRunningTheInstallScript(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Start(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("start: %v", err)
	}

	if runner.contains("bash -s") {
		t.Errorf("start re-ran the install script:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("systemctl start fixture") {
		t.Errorf("start did not start the application's service:\n%s", strings.Join(runner.commands(), "\n"))
	}
	// The proxy is still re-added: the host port is what the user reaches, and
	// stopping released it.
	if !runner.hasPrefix("config device add my-project app-abc123 proxy") {
		t.Errorf("start did not re-add the proxy device:\n%s", strings.Join(runner.commands(), "\n"))
	}
}

// A declared healthcheck is a promise the platform keeps: the app is reported
// running only once its own probe says it is ready. The internal port is
// substituted, so an application writes the probe without knowing which port its
// instance was given.
func TestInstallRunsTheDeclaredHealthcheck(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)
	spec := serviceSpec(applications.ScopeProject, "my-project")
	spec.Application.Healthcheck.Command = "fixture-ping -P {{internalPort}}"

	if err := installer.Install(context.Background(), spec); err != nil {
		t.Fatalf("install: %v", err)
	}

	if !runner.contains("fixture-ping -P 3306") {
		t.Errorf("the healthcheck did not run with the instance's port:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

// An application that declares no probe must not be probed: "ready" for it is the
// install script returning, and inventing a check would be inventing a way for
// a healthy install to fail.
func TestInstallSkipsTheHealthcheckWhenNoneIsDeclared(t *testing.T) {
	runner := newFakeRunner("my-project")
	installer := testInstaller(t, runner)

	if err := installer.Install(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("install: %v", err)
	}

	if runner.contains("sh -c") {
		t.Errorf("probed an application that declares no healthcheck:\n%s",
			strings.Join(runner.commands(), "\n"))
	}
}

// probeRunner runs the real project probe against a private directory.
// The only simulated guest executable is systemctl.
type probeRunner struct {
	*fakeRunner
	root string
}

func (r *probeRunner) Run(ctx context.Context, args ...string) (string, error) {
	i := slices.Index(args, "--")
	if i < 0 || args[0] != "exec" || args[i+1] != "sh" {
		return "", fmt.Errorf("unexpected command %v", args)
	}
	cmdArgs := slices.Clone(args[i+2:])
	for j, name := range cmdArgs {
		if strings.HasPrefix(name, "/") {
			cmdArgs[j] = filepath.Join(r.root, name)
		}
	}
	command := exec.CommandContext(ctx, "sh", cmdArgs...)
	command.Env = append(os.Environ(), "PATH="+r.root+":"+os.Getenv("PATH"))
	out, err := command.CombinedOutput()
	return string(out), err
}

func TestInspectProjectAppChecksFilesServiceAndHealth(t *testing.T) {
	runner := &probeRunner{newFakeRunner("workspace"), t.TempDir()}
	installer := newTestInstaller(t, runner, testRegistry(t), nil)
	spec := serviceSpec(applications.ScopeProject, "workspace")
	spec.Application.Container = &service.ApplicationContainer{Commands: []string{"fixture-command"}}
	spec.Application.Skills = []string{"fixture-skill"}
	spec.Application.Healthcheck.Command = "test {{internalPort}} = 3306"
	write := func(file, body string) {
		t.Helper()
		name := filepath.Join(runner.root, file)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	check := func(installed, healthy bool) {
		t.Helper()
		got, err := installer.InspectProjectApp(t.Context(), spec)
		if err != nil || got.Installed != installed || got.Healthy != healthy {
			t.Fatalf("state=%+v err=%v want installed=%v healthy=%v", got, err, installed, healthy)
		}
	}
	write("systemctl", "#!/bin/sh\nexit 3\n")
	write("/etc/systemd/system/fixture.service", "fixture")
	write("/usr/local/bin/fixture-command", "fixture")
	write(applications.ContainerBuildMarkerDir+"/"+spec.Application.ID+".build", "1")
	write(applications.ContainerSkillsRoot+"/fixture-skill/SKILL.md", "fixture")
	check(false, false)
	write(applications.ContainerSkillsRoot+"/fixture-skill/.skill.sha256", "fixture")
	check(true, false)
	write("systemctl", "#!/bin/sh\ntest \"$*\" = 'is-active --quiet fixture'\n")
	check(true, true)
	spec.Application.Healthcheck.Command = "exit 1"
	check(true, false)
}
