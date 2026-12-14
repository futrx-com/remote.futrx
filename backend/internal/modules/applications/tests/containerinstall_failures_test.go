package tests

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// scriptedRunner is a fakeRunner whose `lxc info` reports status for every
// container, and whose commands containing a key of failures fail with that
// output.
type scriptedRunner struct {
	*fakeRunner
	status   string
	failures map[string]string
}

// newScriptedRunner reports every container in status and fails the commands
// failures names.
func newScriptedRunner(status string, failures map[string]string) *scriptedRunner {
	return &scriptedRunner{fakeRunner: newFakeRunner(), status: status, failures: failures}
}

// Run answers info with the scripted status and fails scripted commands.
func (r *scriptedRunner) Run(ctx context.Context, args ...string) (string, error) {
	joined := strings.Join(args, " ")
	for fragment, output := range r.failures {
		if strings.Contains(joined, fragment) {
			r.calls = append(r.calls, args)
			return output, errors.New("exit status 1")
		}
	}
	if len(args) >= 2 && args[0] == "info" && r.status != "" {
		r.calls = append(r.calls, args)
		return "Name: " + args[1] + "\n" + r.status + "\n", nil
	}
	return r.fakeRunner.Run(ctx, args...)
}

// RunStdin fails scripted commands and otherwise records them.
func (r *scriptedRunner) RunStdin(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	joined := strings.Join(args, " ")
	for fragment, output := range r.failures {
		if strings.Contains(joined, fragment) {
			r.calls = append(r.calls, args)
			return output, errors.New("exit status 1")
		}
	}
	return r.fakeRunner.RunStdin(ctx, stdin, args...)
}

// Every lxc failure on the way is reported with the step that failed, and a
// device or container that is already gone is not a failure at all.
func TestInstallerReportsEachFailingStep(t *testing.T) {
	project := serviceSpec(applications.ScopeProject, "my-project")
	global := serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")
	for _, tc := range []struct {
		name     string
		status   string
		failures map[string]string
		run      func(*testing.T, *scriptedRunner) error
		want     string
	}{
		{"unreadable container state", "", map[string]string{"info": "permission denied"},
			installWith(global), "lxc info futrx-app-abc123"},
		{"unparseable container state", "Architecture: x86_64", nil,
			installWith(global), "could not parse state"},
		{"launch failure", "", map[string]string{"launch": "image not found"},
			installWith(global), "launch app container futrx-app-abc123"},
		{"start failure", "Status: STOPPED", map[string]string{"start futrx-app-abc123": "boom"},
			installWith(global), "start app container futrx-app-abc123"},
		{"install script failure", "", map[string]string{"bash -s": "compile error"},
			installWith(project), "install fixture-service"},
		{"service directory failure", "", map[string]string{"install -d -m 755 /etc/remote/applications/fixture": "read-only"},
			installWith(project), "prepare service fixture"},
		{"environment publication failure", "", map[string]string{"/etc/remote/applications/fixture/environment": "full"},
			installWith(project), "publish service fixture environment"},
		{"unit publication failure", "", map[string]string{"/etc/systemd/system/fixture.service": "full"},
			installWith(project), "publish service fixture unit"},
		{"idle declaration failure", "", map[string]string{"/etc/remote/workspace-idle.d/fixture": "full"},
			installWith(project), "publish service fixture idle declaration"},
		{"systemd reload failure", "", map[string]string{"daemon-reload": "dbus"},
			installWith(project), "reload systemd for fixture"},
		{"enable failure", "", map[string]string{"systemctl enable": "masked"},
			installWith(project), "enable fixture"},
		{"restart failure", "", map[string]string{"systemctl restart": "crashed"},
			installWith(project), "restart fixture"},
		{"proxy failure", "", map[string]string{"config device add": "port in use"},
			installWith(project), "add proxy device app-abc123"},
		{"device removal failure", "", map[string]string{"config device remove": "busy"},
			stopWith(project), "remove device app-abc123"},
		{"service start failure", "", map[string]string{"systemctl start": "failed"},
			startWith(project), "start fixture in my-project"},
		{"dedicated container deletion failure", "", map[string]string{"delete --force": "busy"},
			uninstallWith(global), "delete app container futrx-app-abc123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := newScriptedRunner(tc.status, tc.failures)
			if err := tc.run(t, runner); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

// installWith installs spec through an installer over the scripted runner.
func installWith(spec service.InstallSpec) func(*testing.T, *scriptedRunner) error {
	return func(t *testing.T, r *scriptedRunner) error {
		return newTestInstaller(t, r, testRegistry(t), nil).Install(context.Background(), spec)
	}
}

// stopWith stops spec through an installer over the scripted runner.
func stopWith(spec service.InstallSpec) func(*testing.T, *scriptedRunner) error {
	return func(t *testing.T, r *scriptedRunner) error {
		return newTestInstaller(t, r, testRegistry(t), nil).Stop(context.Background(), spec)
	}
}

// startWith starts spec through an installer over the scripted runner.
func startWith(spec service.InstallSpec) func(*testing.T, *scriptedRunner) error {
	return func(t *testing.T, r *scriptedRunner) error {
		return newTestInstaller(t, r, testRegistry(t), nil).Start(context.Background(), spec)
	}
}

// uninstallWith uninstalls spec through an installer over the scripted runner.
func uninstallWith(spec service.InstallSpec) func(*testing.T, *scriptedRunner) error {
	return func(t *testing.T, r *scriptedRunner) error {
		return newTestInstaller(t, r, testRegistry(t), nil).Uninstall(context.Background(), spec)
	}
}

// A device or a container that is already gone is what removing it wanted.
func TestInstallerTreatsMissingDevicesAndContainersAsRemoved(t *testing.T) {
	runner := newScriptedRunner("", map[string]string{
		"config device remove": "Error: Device doesn't exist",
		"delete --force":       "",
	})
	installer := newTestInstaller(t, runner, testRegistry(t), nil)
	if err := installer.Stop(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("stop with the device already gone: %v", err)
	}
	runner.calls = nil
	if err := installer.Expose(context.Background(), serviceSpec(applications.ScopeProject, "my-project")); err != nil {
		t.Fatalf("expose with the device already gone: %v", err)
	}
	if !runner.hasPrefix("config device add my-project app-abc123 proxy") {
		t.Errorf("expose did not add the proxy device:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if runner.contains("bash -s") || runner.contains("systemctl") {
		t.Errorf("expose touched more than the proxy device:\n%s", strings.Join(runner.commands(), "\n"))
	}
	// A failed delete whose output says nothing about a missing container is
	// still a failure; one whose error carries no output is reported too.
	if err := installer.Uninstall(context.Background(), serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")); err == nil {
		t.Fatal("a failed container deletion was reported as success")
	}
}

// A stopped dedicated container is started, not launched again, before the
// service comes up.
func TestStartRestartsAStoppedDedicatedContainer(t *testing.T) {
	runner := newScriptedRunner("Status: STOPPED", nil)
	installer := newTestInstaller(t, runner, testRegistry(t), nil)
	if err := installer.Start(context.Background(), serviceSpec(applications.ScopeGlobal, "futrx-app-abc123")); err != nil {
		t.Fatalf("start: %v", err)
	}
	if !runner.hasPrefix("start futrx-app-abc123") || runner.hasPrefix("launch ") {
		t.Fatalf("want the stopped container started:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if !runner.contains("ip -4 route get 1.1.1.1") {
		t.Error("did not wait for the container network")
	}
}

// Cleanup runs only inside a running container: a stopped one has to be
// started first, which the caller decides.
func TestUninstallRefusesCleanupInAStoppedProjectContainer(t *testing.T) {
	catalog := fixtureCatalog()
	manifest := string(catalog["applications/"+fixtureService+"/application.json"].Data)
	manifest = strings.Replace(manifest, `"version": "1.0.0",`, `"version": "1.0.0", "uninstall": "infra/uninstall.sh",`, 1)
	catalog["applications/"+fixtureService+"/application.json"] = &fstest.MapFile{Data: []byte(manifest)}
	catalog["applications/"+fixtureService+"/infra/uninstall.sh"] = &fstest.MapFile{Data: []byte("echo cleanup\n")}
	registry, err := service.NewCatalog(catalog, nil)
	if err != nil {
		t.Fatal(err)
	}
	runner := newScriptedRunner("Status: STOPPED", nil)
	installer := newTestInstaller(t, runner, registry, nil)
	err = installer.Uninstall(context.Background(), serviceSpec(applications.ScopeProject, "my-project"))
	if err == nil || !strings.Contains(err.Error(), "start project container my-project before uninstalling") {
		t.Fatalf("uninstall = %v, want a request to start the container first", err)
	}
	if len(runner.stdinBodies) != 0 {
		t.Fatal("ran cleanup in a stopped container")
	}
}

// Skills are published into the project workspace on install and taken back
// on uninstall; a global copy has no workspace to publish into.
func TestInstallPublishesAndUninstallRemovesSkills(t *testing.T) {
	catalog, err := skillCatalog(map[string]string{
		"applications/kit/skills/mount-bucket/SKILL.md": "# using the mounted bucket\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	application, _ := catalog.Get("kit")
	spec := func(scope applications.Scope) service.InstallSpec {
		return service.InstallSpec{Application: application, Instance: applications.Instance{
			ID: "kit1", ApplicationID: "kit", Scope: scope, ContainerName: "my-project",
		}}
	}

	runner := newFakeRunner("my-project")
	installer := newTestInstaller(t, runner, catalog, nil)
	if err := installer.Install(context.Background(), spec(applications.ScopeProject)); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !runner.contains("install -d -m 755 /workspace/.agents/skills/mount-bucket") {
		t.Errorf("skill directory not created:\n%s", strings.Join(runner.commands(), "\n"))
	}
	if got := runner.pushed["my-project/workspace/.agents/skills/mount-bucket/SKILL.md"]; got != "# using the mounted bucket\n" {
		t.Errorf("published skill = %q", got)
	}
	if err := installer.Uninstall(context.Background(), spec(applications.ScopeProject)); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if runner.contains("rm -rf /workspace/.agents/skills/mount-bucket") || !runner.contains("remove-skill /workspace/.agents/skills/mount-bucket") {
		t.Errorf("skill not removed:\n%s", strings.Join(runner.commands(), "\n"))
	}

	global := newFakeRunner("my-project")
	installer = newTestInstaller(t, global, catalog, nil)
	if err := installer.Install(context.Background(), spec(applications.ScopeGlobal)); err != nil {
		t.Fatalf("global install: %v", err)
	}
	if global.contains("/workspace/.agents/skills") {
		t.Errorf("a global copy published skills:\n%s", strings.Join(global.commands(), "\n"))
	}

	unreadable := spec(applications.ScopeProject)
	unreadable.Application.Skills = []string{"never-shipped"}
	err = newTestInstaller(t, newFakeRunner("my-project"), catalog, nil).Install(context.Background(), unreadable)
	if err == nil || !strings.Contains(err.Error(), `skill "never-shipped" is declared by application "kit" but cannot be read`) {
		t.Fatalf("install = %v, want the unreadable skill reported", err)
	}
	failing := newScriptedRunner("", map[string]string{"install -d -m 755 /workspace/.agents/skills": "read-only"})
	err = newTestInstaller(t, failing, catalog, nil).Install(context.Background(), spec(applications.ScopeProject))
	if err == nil || !strings.Contains(err.Error(), `skill "mount-bucket": create`) {
		t.Fatalf("install = %v, want the skill directory failure", err)
	}
}

// An application without an install script for its id cannot be installed,
// and an installer without a host tool installer cannot install host tools.
func TestInstallReportsMissingScriptsAndHostToolInstaller(t *testing.T) {
	spec := serviceSpec(applications.ScopeProject, "my-project")
	spec.Application.ID = "unknown"
	err := testInstaller(t, newFakeRunner("my-project")).Install(context.Background(), spec)
	if err == nil || !strings.Contains(err.Error(), `no install script for application "unknown"`) {
		t.Fatalf("install = %v, want the missing script reported", err)
	}

	catalog := testRegistry(t)
	hostTools := hostToolSpec(t, catalog, nil)
	err = containerinstall.New(newFakeRunner("project"), catalog, nil).Install(context.Background(), hostTools)
	if err == nil || !strings.Contains(err.Error(), "host tool installer unavailable") {
		t.Fatalf("install = %v, want the missing host tool installer reported", err)
	}
}

func TestCleanupFailureIsRetryable(t *testing.T) {
	for _, step := range []string{"disable-service", "rm -f /etc/systemd/system", "daemon-reload", "remove-skill"} {
		spec := serviceSpec(applications.ScopeProject, "my-project")
		spec.Application.Skills = []string{"example"}
		runner := newScriptedRunner("Status: RUNNING", map[string]string{step: "permission denied"})
		installer := newTestInstaller(t, runner, testRegistry(t), nil)
		if err := installer.Uninstall(t.Context(), spec); err == nil {
			t.Errorf("%s failure ignored", step)
		}
	}
}
