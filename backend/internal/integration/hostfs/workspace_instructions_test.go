package hostfs

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestPrepareProjectSeedsOnlyMissingWorkspaceInstructions(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "workspace")
	preparer := NewWorkspacePreparer(os.Getuid(), os.Getgid())
	file := filepath.Join(workspace, workspaceInstructionsFile)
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
	if err := os.WriteFile(file, []byte(rules), 0600); err != nil {
		t.Fatal(err)
	}
	ensure(rules)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	ensure("")
	ensure("")
}

func TestReadWorkspaceInstructionsIsConfinedToProject(t *testing.T) {
	workspace := t.TempDir()
	file := filepath.Join(workspace, workspaceInstructionsFile)
	if got, err := ReadWorkspaceInstructions(workspace); got != "" || err != nil {
		t.Fatalf("missing: %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "rules.md"), []byte("project rules"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("rules.md", file); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadWorkspaceInstructions(workspace); got != "project rules" || err != nil {
		t.Fatalf("in-workspace symlink: %q, %v", got, err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "other-project.md")
	if err := os.WriteFile(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	if err := NewWorkspacePreparer(os.Getuid(), os.Getgid()).PrepareProject(workspace); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadWorkspaceInstructions(workspace); got != "" || err == nil {
		t.Fatalf("escaped workspace: %q, %v", got, err)
	}
	if got, err := os.Readlink(file); got != outside || err != nil {
		t.Fatalf("existing link changed: %q, %v", got, err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(file, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadWorkspaceInstructions(workspace); err == nil {
		t.Fatal("accepted FIFO")
	}
}

func TestReadWorkspaceInstructionsReturnsFullContents(t *testing.T) {
	workspace := t.TempDir()
	path := filepath.Join(workspace, workspaceInstructionsFile)
	want := strings.Repeat("x", 1<<20) + "\x00\xffend"
	if err := os.WriteFile(path, []byte(want), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadWorkspaceInstructions(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatal("workspace instruction bytes changed")
	}
}
