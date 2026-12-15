package release

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// selectFixture is an origin with an untagged commit that predates
// remote-infra, two releases on one commit and an untagged main after them,
// and an installation cloned shallowly from main the way install.sh
// bootstraps it.
type selectFixture struct {
	origin   string
	install  string
	legacy   string
	released string
	main     string
}

// newSelectFixture commits a tree without remote-infra, adds it and
// publishes 0.21.0 and 0.21.1 on one commit, then an unreleased commit on
// main, and clones main.
func newSelectFixture(t *testing.T) selectFixture {
	t.Helper()
	f := selectFixture{origin: newRepo(t)}
	gitRun(t, f.origin, "checkout", "--quiet", "-b", "main")
	gitRun(t, f.origin, "commit", "--quiet", "--allow-empty", "-m", "shell installer")
	f.legacy = gitOut(t, f.origin, "rev-parse", "HEAD")
	entryPoint := filepath.Join(f.origin, InfraEntryPoint)
	if err := os.MkdirAll(filepath.Dir(entryPoint), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entryPoint, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitRun(t, f.origin, "add", InfraEntryPoint)
	gitRun(t, f.origin, "commit", "--quiet", "-m", "release")
	f.released = gitOut(t, f.origin, "rev-parse", "HEAD")
	gitRun(t, f.origin, "tag", "0.21.0")
	gitRun(t, f.origin, "tag", "0.21.1")
	gitRun(t, f.origin, "commit", "--quiet", "--allow-empty", "-m", "unreleased")
	f.main = gitOut(t, f.origin, "rev-parse", "HEAD")
	f.install = filepath.Join(t.TempDir(), "install")
	gitRun(t, filepath.Dir(f.install), "clone", "--quiet", "--depth=1", "--branch", "main", "--single-branch", "file://"+f.origin, f.install)
	return f
}

// checkout opens the installation.
func (f selectFixture) checkout() Checkout {
	return Checkout{Repo: git.Open(host.Exec{}, f.install)}
}

// head returns the installation's HEAD.
func (f selectFixture) head(t *testing.T) string {
	return gitOut(t, f.install, "rev-parse", "HEAD")
}

func TestSelectPicksTheHighestReleaseNotUntaggedMain(t *testing.T) {
	f := newSelectFixture(t)
	selection, err := f.checkout().Select(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	want := Selection{Ref: "0.21.1", Commit: f.released, Previous: f.main, Moved: true}
	if selection != want {
		t.Fatalf("selection = %+v, want %+v", selection, want)
	}
	if f.head(t) != f.released {
		t.Fatal("checkout followed untagged main instead of the release")
	}
	again, err := f.checkout().Select(context.Background(), "")
	if err != nil || again.Moved || again.Ref != "0.21.1" {
		t.Fatalf("reselecting the installed release = %+v, %v; want unmoved", again, err)
	}
}

func TestSelectIgnoresARetractedRelease(t *testing.T) {
	f := newSelectFixture(t)
	if _, err := f.checkout().Select(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	gitRun(t, f.origin, "tag", "-d", "0.21.1")
	selection, err := f.checkout().Select(context.Background(), "")
	if err != nil || selection.Ref != "0.21.0" {
		t.Fatalf("selection = %+v, %v; want the remaining 0.21.0", selection, err)
	}
	if tags := gitOut(t, f.install, "tag", "--list", "0.21.1"); tags != "" {
		t.Fatal("the retracted tag was not pruned")
	}
}

func TestSelectFetchesARequestedCandidate(t *testing.T) {
	f := newSelectFixture(t)
	gitRun(t, f.origin, "checkout", "--quiet", "-b", "candidate")
	gitRun(t, f.origin, "commit", "--quiet", "--allow-empty", "-m", "candidate")
	candidate := gitOut(t, f.origin, "rev-parse", "HEAD")
	gitRun(t, f.origin, "config", "uploadpack.allowReachableSHA1InWant", "true")
	selection, err := f.checkout().Select(context.Background(), candidate)
	if err != nil {
		t.Fatal(err)
	}
	if selection.Ref != candidate || selection.Commit != candidate || !selection.Moved || f.head(t) != candidate {
		t.Fatalf("selection = %+v, head %s; want the candidate", selection, f.head(t))
	}
}

func TestSelectPrefersATagOverABranch(t *testing.T) {
	f := newSelectFixture(t)
	gitRun(t, f.origin, "branch", "0.21.0", f.main)
	gitRun(t, f.install, "fetch", "--quiet", "origin", "+refs/heads/0.21.0:refs/heads/0.21.0")
	selection, err := f.checkout().Select(context.Background(), "0.21.0")
	if err != nil || selection.Commit != f.released {
		t.Fatalf("selection = %+v, %v; want the tagged release %s", selection, err, f.released)
	}
}

func TestSelectWithoutAReleaseFails(t *testing.T) {
	f := newSelectFixture(t)
	gitRun(t, f.origin, "tag", "-d", "0.21.0")
	gitRun(t, f.origin, "tag", "-d", "0.21.1")
	gitRun(t, f.origin, "tag", "0.21")
	if _, err := f.checkout().Select(context.Background(), ""); !errors.Is(err, ErrNoRelease) {
		t.Fatalf("err = %v, want ErrNoRelease", err)
	}
	if f.head(t) != f.main {
		t.Fatal("a failed selection moved the checkout")
	}
}

func TestResolveFlagsAReleaseThatPredatesRemoteInfraWithoutMoving(t *testing.T) {
	f := newSelectFixture(t)
	gitRun(t, f.origin, "tag", "0.20.0", f.legacy)
	selection, err := f.checkout().Resolve(context.Background(), "0.20.0")
	if err != nil {
		t.Fatal(err)
	}
	want := Selection{Ref: "0.20.0", Commit: f.legacy, Previous: f.main, Legacy: true}
	if selection != want {
		t.Fatalf("selection = %+v, want %+v", selection, want)
	}
	if f.head(t) != f.main {
		t.Fatal("resolving a release moved the checkout")
	}
	moved, err := f.checkout().MoveTo(context.Background(), selection)
	if err != nil || !moved.Moved || f.head(t) != f.legacy {
		t.Fatalf("MoveTo = %+v, %v, head %s; want the legacy release checked out", moved, err, f.head(t))
	}

	current, err := f.checkout().Resolve(context.Background(), "0.21.0")
	if err != nil || current.Legacy || current.Commit != f.released {
		t.Fatalf("Resolve(0.21.0) = %+v, %v; want a remote-infra release", current, err)
	}
}
