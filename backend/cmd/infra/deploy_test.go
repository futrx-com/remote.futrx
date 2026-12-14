package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// deployFixture is an installed 0.4.0 checkout whose origin also has 0.4.1
// and 0.4.2 on one commit and 0.5.0 on the next.
type deployFixture struct {
	install      string
	installed    string
	patchRelease string
	nextMinor    string
	runner       *hosttest.Runner
	store        *fakeStore
	health       *fakeHealth
	stderr       *strings.Builder
}

func newDeployFixture(t *testing.T) *deployFixture {
	t.Helper()
	origin, install := releaseCheckout(t)
	f := &deployFixture{install: install, runner: hosttest.New(t), store: &fakeStore{}, health: &fakeHealth{}}
	f.installed = commit(t, origin, "installed", "0.4.0")
	f.patchRelease = commit(t, origin, "patch", "0.4.1", "0.4.2")
	f.nextMinor = commit(t, origin, "minor", "0.5.0")
	runGit(t, filepath.Dir(install), "clone", "--quiet", origin, install)
	runGit(t, install, "reset", "--quiet", "--hard", f.installed)
	writeFile(t, filepath.Join(install, "backend", "remote"), "previous binary", 0o755)

	f.runner.On("npm install").Return("added 1 package\n")
	f.runner.On("npm run build")
	f.runner.On("go build").Do(buildOutput("staged binary"))
	f.runner.On("systemctl")
	return f
}

// deployer returns a deployer over the fixture.
func (f *deployFixture) deployer() deployer {
	console, _, _ := testConsole()
	return deployer{
		runner:        gitRunner{f.runner},
		console:       console,
		conversations: f.store,
		health:        f.health,
		installDir:    f.install,
		service:       defaultServiceName,
		port:          defaultServicePort,
	}
}

func TestDeployInstallsTheSelectedPatchRelease(t *testing.T) {
	f := newDeployFixture(t)
	if err := f.deployer().Deploy(context.Background(), "0.4.1"); err != nil {
		t.Fatal(err)
	}
	if head := runGit(t, f.install, "rev-parse", "HEAD"); head != f.patchRelease {
		t.Fatalf("checkout is at %s, want %s", head, f.patchRelease)
	}
	if got := readFile(t, filepath.Join(f.install, "backend", "remote")); got != "staged binary" {
		t.Fatalf("live binary is %q", got)
	}
	// Two tags share the commit; the selected one is stamped, not whichever
	// git describe would choose.
	build := f.runner.Commands()[indexOf(f.runner.Calls(), "go build")]
	if !strings.Contains(strings.Join(build.Args, " "), "-X main.buildVersion=0.4.1") {
		t.Fatalf("backend build is not stamped with the selected tag: %v", build.Args)
	}
	if got := strings.Join(f.store.calls, ","); got != "check,migrate,clear" {
		t.Fatalf("storage calls = %s", got)
	}
	if !f.runner.Ran("systemctl restart remote.futrx.service") {
		t.Fatal("service was not restarted")
	}
	assertStageRemoved(t, f.install)
}

func TestDeployRestoresThePreviousReleaseWhenHealthFails(t *testing.T) {
	f := newDeployFixture(t)
	f.health.err = errors.New("backend did not respond")
	if err := f.deployer().Deploy(context.Background(), "0.4.2"); err == nil {
		t.Fatal("deployment accepted a failed health check")
	}
	if head := runGit(t, f.install, "rev-parse", "HEAD"); head != f.installed {
		t.Fatalf("failed deployment left the checkout at %s", head)
	}
	if got := readFile(t, filepath.Join(f.install, "backend", "remote")); got != "previous binary" {
		t.Fatalf("failed deployment left binary %q", got)
	}
	if restarts := strings.Count(strings.Join(f.runner.Calls(), "\n"), "systemctl restart remote.futrx.service"); restarts != 2 {
		t.Fatalf("expected a deploy restart and a rollback restart, got %d: %v", restarts, f.runner.Calls())
	}
	assertStageRemoved(t, f.install)
}

func TestDeployStopsTheServiceWhenRollbackIsNotStorageSafe(t *testing.T) {
	f := newDeployFixture(t)
	f.health.err = errors.New("backend did not respond")
	f.store.rollbackErr = errors.New("SQLite cutover is complete")
	if err := f.deployer().Deploy(context.Background(), "0.4.2"); err == nil {
		t.Fatal("deployment accepted a failed health check")
	}
	if !f.runner.Ran("systemctl stop remote.futrx.service") {
		t.Fatal("service was not stopped")
	}
	if head := runGit(t, f.install, "rev-parse", "HEAD"); head != f.patchRelease {
		t.Fatal("an unsafe rollback reset the checkout")
	}
	if got := readFile(t, filepath.Join(f.install, "backend", "remote")); got != "staged binary" {
		t.Fatal("an unsafe rollback restored a binary that cannot read the store")
	}
}

func TestDeployLeavesAPausedMigrationForRecovery(t *testing.T) {
	f := newDeployFixture(t)
	f.store.migrateErr = errors.New("import failed")
	writeFile(t, filepath.Join(f.install, "data", "conversation-migration", "progress"), "failed", 0o600)
	if err := f.deployer().Deploy(context.Background(), "0.4.2"); err == nil {
		t.Fatal("deployment accepted a failed migration")
	}
	for _, call := range f.store.calls {
		if call == "rollback-safe" {
			t.Fatal("rolled back while chat is paused for migration recovery")
		}
	}
	if f.runner.Ran("systemctl stop") || strings.Count(strings.Join(f.runner.Calls(), "\n"), "systemctl restart") != 0 {
		t.Fatalf("touched the service during migration recovery: %v", f.runner.Calls())
	}
}

func TestDeployRefusesAMinorRelease(t *testing.T) {
	f := newDeployFixture(t)
	err := f.deployer().Deploy(context.Background(), "0.5.0")
	var status exitStatus
	if !errors.As(err, &status) || status != 1 {
		t.Fatalf("cross-minor deployment returned %v", err)
	}
	if head := runGit(t, f.install, "rev-parse", "HEAD"); head != f.installed {
		t.Fatal("cross-minor refusal changed the installed checkout")
	}
	if f.runner.Ran("go build") || f.runner.Ran("systemctl") {
		t.Fatalf("cross-minor refusal built or touched the service: %v", f.runner.Calls())
	}
}

func TestDeployRejectsAMissingTag(t *testing.T) {
	f := newDeployFixture(t)
	err := f.deployer().Deploy(context.Background(), "0.4.9")
	if err == nil || !strings.Contains(err.Error(), "release tag is unavailable after fetching origin: 0.4.9") {
		t.Fatalf("missing tag returned %v", err)
	}
}

func TestDeployArgumentErrorsExitWithUsageStatus(t *testing.T) {
	for _, args := range [][]string{nil, {"--ref"}, {"--bogus"}, {"0.4.1"}} {
		err := runDeployApp(context.Background(), args)
		var status exitStatus
		if !errors.As(err, &status) || status != 2 {
			t.Errorf("args %v returned %v, want exit status 2", args, err)
		}
	}
}

// assertStageRemoved fails when a deployment left staged binaries behind.
func assertStageRemoved(t *testing.T, install string) {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(install, "backend", ".app-deploy.*"))
	if len(matches) > 0 {
		t.Fatalf("staging left behind: %v", matches)
	}
	if _, err := os.Stat(filepath.Join(install, "backend", "remote")); err != nil {
		t.Fatal(err)
	}
}
