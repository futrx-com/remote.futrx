package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
)

// workspaceFixture is a checkout whose HEAD carries 0.21.0 and 0.21.1, plus
// an untagged commit on top that tests can move to.
type workspaceFixture struct {
	checkout  string
	tagged    string
	untagged  string
	runner    *hosttest.Runner
	marker    string
	markerSaw bool
}

func newWorkspaceFixture(t *testing.T) *workspaceFixture {
	t.Helper()
	checkout := t.TempDir()
	git(t, checkout, "init", "--quiet")
	f := &workspaceFixture{checkout: checkout, runner: hosttest.New(t)}
	f.tagged = commit(t, checkout, "release", "0.21.0", "0.21.1")
	f.untagged = commit(t, checkout, "unreleased")
	git(t, checkout, "reset", "--quiet", "--hard", f.tagged)
	f.marker = filepath.Join(t.TempDir(), "self-update", "maintenance.json")
	f.runner.Have("lxc")
	f.runner.On("go build").Do(buildOutput("migrate"))
	f.runner.On("go run ./cmd/build-base-image")
	f.runner.On("go run ./cmd/upgrade-workspaces").Do(func(host.Command) (string, error) {
		_, err := os.Stat(f.marker)
		f.markerSaw = err == nil
		return "", nil
	})
	return f
}

// upgrade returns a workspace upgrade over the fixture.
func (f *workspaceFixture) upgrade() workspaceUpgrade {
	console, _, _ := testConsole()
	return workspaceUpgrade{
		runner:          gitRunner{f.runner},
		console:         console,
		checkout:        f.checkout,
		dataDir:         filepath.Join(f.checkout, "data"),
		maintenanceFile: f.marker,
		rebake:          false,
	}
}

// upgradeArgs returns the arguments cmd/upgrade-workspaces ran with.
func (f *workspaceFixture) upgradeArgs(t *testing.T) string {
	t.Helper()
	calls := f.runner.Calls()
	i := indexOf(calls, "go run ./cmd/upgrade-workspaces")
	if i < 0 {
		t.Fatalf("cmd/upgrade-workspaces did not run: %v", calls)
	}
	return calls[i]
}

func TestWorkspaceUpgradeUsesTheSelectedRelease(t *testing.T) {
	f := newWorkspaceFixture(t)
	u := f.upgrade()
	u.selectedRef = "0.21.0"
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	args := f.upgradeArgs(t)
	if !strings.Contains(args, "/migrate --target-version=0.21.0") {
		t.Fatalf("selected release was not the migration target: %s", args)
	}
	if !f.markerSaw {
		t.Fatal("maintenance marker was not held during replacement")
	}
	if _, err := os.Stat(f.marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("maintenance marker survived the upgrade")
	}
	cmd := f.runner.Commands()[indexOf(f.runner.Calls(), "go run ./cmd/upgrade-workspaces")]
	if cmd.Dir != filepath.Join(f.checkout, "backend") || !contains(cmd.Env, "DATA_DIR="+filepath.Join(f.checkout, "data")) {
		t.Fatalf("upgrade ran in %q with %v", cmd.Dir, cmd.Env)
	}
}

func TestWorkspaceUpgradeRefusesAnOverrideOfATaggedRelease(t *testing.T) {
	f := newWorkspaceFixture(t)
	u := f.upgrade()
	u.selectedRef = "0.21.0"
	u.targetVersion = "0.22.0"
	if err := u.Run(context.Background()); err == nil {
		t.Fatal("allowed an override for a tagged release")
	}
	if f.runner.Ran("go run") {
		t.Fatal("ran workspace replacement after refusing the target")
	}
}

func TestWorkspaceUpgradeDefaultsToTheHighestTagOnHead(t *testing.T) {
	f := newWorkspaceFixture(t)
	if err := f.upgrade().Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if args := f.upgradeArgs(t); !strings.Contains(args, "--target-version=0.21.1") {
		t.Fatalf("expected the highest tag on HEAD: %s", args)
	}
}

func TestWorkspaceUpgradeOfAnUntaggedCheckout(t *testing.T) {
	f := newWorkspaceFixture(t)
	git(t, f.checkout, "reset", "--quiet", "--hard", f.untagged)
	u := f.upgrade()
	u.selectedRef = "main"
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if args := f.upgradeArgs(t); strings.Contains(args, "--target-version") {
		t.Fatalf("untagged checkout forwarded an implicit migration version: %s", args)
	}

	f = newWorkspaceFixture(t)
	git(t, f.checkout, "reset", "--quiet", "--hard", f.untagged)
	u = f.upgrade()
	u.targetVersion = "0.22.0"
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if args := f.upgradeArgs(t); !strings.Contains(args, "--target-version=0.22.0") {
		t.Fatalf("explicit target was not used on an untagged checkout: %s", args)
	}
}

func TestWorkspaceDryRunChangesNothing(t *testing.T) {
	f := newWorkspaceFixture(t)
	u := f.upgrade()
	u.dryRun = true
	u.rebake = true
	u.includeBusy = true
	u.progressFile = "/run/progress.json"
	if err := u.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.runner.Ran("go run ./cmd/build-base-image") || f.runner.Ran("go build") {
		t.Fatalf("dry run built something: %v", f.runner.Calls())
	}
	if f.markerSaw {
		t.Fatal("dry run entered maintenance mode")
	}
	if args := f.upgradeArgs(t); args != "go run ./cmd/upgrade-workspaces --dry-run --include-busy --progress-file /run/progress.json" {
		t.Fatalf("dry run arguments: %s", args)
	}
}

func TestWorkspaceUpgradeReleasesMaintenanceOnFailure(t *testing.T) {
	f := newWorkspaceFixture(t)
	f.runner.On("go run ./cmd/upgrade-workspaces").Fail(1, "replacement failed")
	u := f.upgrade()
	u.rebake = true
	if err := u.Run(context.Background()); err == nil {
		t.Fatal("upgrade accepted a failed replacement")
	}
	if indexOf(f.runner.Calls(), "go run ./cmd/build-base-image -overwrite") < 0 {
		t.Fatal("rebake did not run")
	}
	if _, err := os.Stat(f.marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("maintenance marker survived a failed upgrade")
	}
}

func TestMaintenanceMarkerMatchesTheServerContract(t *testing.T) {
	path := filepath.Join(t.TempDir(), "self-update", "maintenance.json")
	if err := writeMaintenanceMarker(path, 4242, testTime); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "{\"pid\":4242,\"startedAt\":1700000000}\n" {
		t.Fatalf("marker = %q", got)
	}
	info, _ := os.Stat(path)
	dir, _ := os.Stat(filepath.Dir(path))
	if info.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
		t.Fatalf("marker modes %v %v", info.Mode(), dir.Mode())
	}
}
