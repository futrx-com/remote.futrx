package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/integration/hostfs"
)

// hostfsPreparer returns a preparer that hands directories to the test user.
func hostfsPreparer() *hostfs.WorkspacePreparer {
	return hostfs.NewWorkspacePreparer(os.Getuid(), os.Getgid())
}

func TestHostfsWorkspacePreparerDoesNotFollowSymlinks(t *testing.T) {
	root := t.TempDir()
	profile := filepath.Join(root, ".browser", "profile")
	if err := os.MkdirAll(profile, 0o755); err != nil {
		t.Fatal(err)
	}

	dangling := filepath.Join(profile, "SingletonCookie")
	if err := os.Symlink("missing-cookie-target", dangling); err != nil {
		t.Fatal(err)
	}
	loop := filepath.Join(root, "workspace-loop")
	if err := os.Symlink(".", loop); err != nil {
		t.Fatal(err)
	}

	if err := hostfsPreparer().Prepare(root); err != nil {
		t.Fatalf("Prepare() with workspace symlinks: %v", err)
	}

	for _, path := range []string{dangling, loop} {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatalf("Lstat(%q): %v", path, err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%q stopped being a symlink", path)
		}
	}
}

func TestHostfsPrepareProjectSeedsOnlyMissingWorkspaceInstructions(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "workspace")
	preparer := hostfsPreparer()
	file := filepath.Join(workspace, "AGENTS.md")
	ensure := func(want string) {
		t.Helper()
		if err := preparer.PrepareProject(workspace); err != nil {
			t.Fatal(err)
		}
		if actual, err := os.ReadFile(file); err != nil || string(actual) != want {
			t.Fatalf("AGENTS.md = %q, %v; want %q", actual, err, want)
		}
	}
	ensure("")
	const rules = "# Local rules\n"
	if err := os.WriteFile(file, []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	ensure(rules)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	ensure("")
	ensure("")
}

func TestHostfsPrepareProjectKeepsExistingInstructionsLink(t *testing.T) {
	workspace := t.TempDir()
	file := filepath.Join(workspace, "AGENTS.md")
	outside := filepath.Join(t.TempDir(), "other-project.md")
	if err := os.WriteFile(outside, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	if err := hostfsPreparer().PrepareProject(workspace); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(file); got != outside || err != nil {
		t.Fatalf("existing link changed: %q, %v", got, err)
	}
	if got, err := os.ReadFile(outside); string(got) != "private" || err != nil {
		t.Fatalf("link target changed: %q, %v", got, err)
	}
}

func TestHostfsPreparePrivateLimitsDirectoryToOwner(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "agent-home", "claude")
	if err := hostfsPreparer().PreparePrivate(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("mode = %o, want 700", got)
	}
}

func TestHostfsEmptyTreatsMissingAndEmptyAlike(t *testing.T) {
	preparer := hostfsPreparer()
	root := t.TempDir()
	for _, tc := range []struct {
		name  string
		setup func(string) error
		want  bool
	}{
		{"missing", func(string) error { return nil }, true},
		{"empty", func(path string) error { return os.Mkdir(path, 0o755) }, true},
		{"populated", func(path string) error {
			if err := os.Mkdir(path, 0o755); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(path, "state.json"), []byte("{}"), 0o600)
		}, false},
	} {
		path := filepath.Join(root, tc.name)
		if err := tc.setup(path); err != nil {
			t.Fatal(err)
		}
		got, err := preparer.Empty(path)
		if err != nil || got != tc.want {
			t.Fatalf("%s: Empty() = %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}

func TestHostfsStageInstallReplacesEmptyDirectory(t *testing.T) {
	preparer := hostfsPreparer()
	target := filepath.Join(t.TempDir(), "claude")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	staging, err := preparer.Stage(target)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(staging) != filepath.Dir(target) {
		t.Fatalf("staging %q is not beside %q", staging, target)
	}
	pulled := filepath.Join(staging, ".claude")
	if err := os.MkdirAll(pulled, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pulled, "settings.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := preparer.Install(staging, ".claude", target); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(target, "settings.json")); string(got) != "{}" || err != nil {
		t.Fatalf("installed settings = %q, %v", got, err)
	}
	if err := preparer.Discard(staging); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(staging); !os.IsNotExist(err) {
		t.Fatalf("staging left behind: %v", err)
	}
}
