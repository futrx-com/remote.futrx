package tests

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
)

// setupWorkspace creates a workspace with a source file and a dotfile, and a
// secret next to it.
func setupWorkspace(t *testing.T) (root, secret string) {
	t.Helper()
	base := t.TempDir()
	root = filepath.Join(base, "workspace")
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "app.go"), []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	secret = filepath.Join(base, "outside-secret.txt")
	if err := os.WriteFile(secret, []byte("top secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, secret
}

func TestOpenFileRejectsTraversal(t *testing.T) {
	root, _ := setupWorkspace(t)
	store := storage.New()

	for _, rel := range []string{"../outside-secret.txt", "src/../../outside-secret.txt", "/etc/hosts"} {
		if _, _, _, err := store.OpenFile(root, rel); err == nil {
			t.Fatalf("OpenFile(%q) succeeded, want error", rel)
		}
	}
}

func TestSymlinkInsideWorkspaceIsAllowed(t *testing.T) {
	root, _ := setupWorkspace(t)
	store := storage.New()

	link := filepath.Join(root, "alias.go")
	if err := os.Symlink(filepath.Join(root, "src", "app.go"), link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	rc, _, _, err := store.OpenFile(root, "alias.go")
	if err != nil {
		t.Fatalf("OpenFile via in-workspace symlink: %v", err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "package main" {
		t.Fatalf("unexpected content %q", data)
	}
}

func TestRootedOpenRejectsParentSymlinkSwapAfterResolve(t *testing.T) {
	root, _ := setupWorkspace(t)
	checkedParent := filepath.Join(root, "checked")
	if err := os.MkdirAll(checkedParent, 0o755); err != nil {
		t.Fatalf("mkdir checked parent: %v", err)
	}
	if err := os.WriteFile(filepath.Join(checkedParent, "secret.txt"), []byte("inside"), 0o644); err != nil {
		t.Fatalf("write checked file: %v", err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}

	workspace, err := storage.OpenWorkspace(root)
	if err != nil {
		t.Fatalf("open secure workspace: %v", err)
	}
	defer workspace.Close()
	resolved, err := workspace.Resolve("checked/secret.txt")
	if err != nil {
		t.Fatalf("resolve checked file: %v", err)
	}
	if err := os.Rename(checkedParent, filepath.Join(root, "checked-original")); err != nil {
		t.Fatalf("rename checked parent: %v", err)
	}
	if err := os.Symlink(outside, checkedParent); err != nil {
		t.Fatalf("replace checked parent with symlink: %v", err)
	}

	file, _, err := workspace.OpenRegular(resolved)
	if file != nil {
		_ = file.Close()
		t.Fatal("rooted open followed swapped parent outside workspace")
	}
	if err == nil {
		t.Fatal("rooted open unexpectedly succeeded after parent symlink swap")
	}
}

func TestOpenFileRejectsNamedPipeWithoutBlocking(t *testing.T) {
	root, _ := setupWorkspace(t)
	pipePath := filepath.Join(root, "events.pipe")
	if err := syscall.Mkfifo(pipePath, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	store := storage.New()

	err := awaitPipeOperation(t, pipePath, func() error {
		file, _, _, err := store.OpenFile(root, "events.pipe")
		if file != nil {
			_ = file.Close()
		}
		return err
	})
	if err == nil {
		t.Fatal("OpenFile accepted a named pipe")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenFile(named pipe) error = %v, want os.ErrNotExist", err)
	}

	// Opened directly, the pipe is refused without blocking either.
	workspace, err := storage.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()
	err = awaitPipeOperation(t, pipePath, func() error {
		file, _, err := workspace.OpenRegular("events.pipe")
		if file != nil {
			_ = file.Close()
		}
		return err
	})
	if !errors.Is(err, workspacefiles.ErrNotRegularFile) {
		t.Fatalf("OpenRegular(named pipe) error = %v, want ErrNotRegularFile", err)
	}
}

// awaitPipeOperation runs operation and fails the test if it blocks on the
// named pipe at pipePath.
func awaitPipeOperation(t *testing.T, pipePath string, operation func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- operation()
	}()

	select {
	case err := <-done:
		return err
	case <-time.After(time.Second):
		// Pair with an accidentally blocking reader so the test can clean up before
		// reporting the regression instead of leaking a stuck goroutine.
		writerDone := make(chan struct{})
		go func() {
			writer, _ := os.OpenFile(pipePath, os.O_WRONLY, 0)
			if writer != nil {
				_ = writer.Close()
			}
			close(writerDone)
		}()
		<-done
		<-writerDone
		t.Fatal("filesystem operation blocked while opening a named pipe")
		return nil
	}
}

func TestOpenFileRejectsEscapingSymlink(t *testing.T) {
	root, secret := setupWorkspace(t)
	if err := os.Symlink(secret, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if file, _, _, err := storage.New().OpenFile(root, "escape"); err == nil {
		file.Close()
		t.Fatal("escaping symlink was opened")
	} else if !errors.Is(err, workspacefiles.ErrPathEscapesWorkspace) {
		t.Fatalf("escaping symlink error = %v, want ErrPathEscapesWorkspace", err)
	}
}

func TestStoreOpenFile(t *testing.T) {
	root, _ := setupWorkspace(t)
	store := storage.New()
	modTime := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(root, "src", "app.go"), modTime, modTime); err != nil {
		t.Fatal(err)
	}

	content, name, gotTime, err := store.OpenFile(root, "src/app.go")
	if err != nil {
		t.Fatal(err)
	}
	defer content.Close()
	data, _ := io.ReadAll(content)
	if string(data) != "package main" || name != "app.go" || !gotTime.Equal(modTime) {
		t.Fatalf("OpenFile = %q %q %v", data, name, gotTime)
	}

	// The workspace root may itself be a symlink.
	linkedRoot := filepath.Join(t.TempDir(), "linked-workspace")
	if err := os.Symlink(root, linkedRoot); err != nil {
		t.Fatal(err)
	}
	if content, _, _, err := store.OpenFile(linkedRoot, ".env"); err != nil {
		t.Fatalf("OpenFile through a linked root: %v", err)
	} else {
		_ = content.Close()
	}

	for _, tc := range []struct {
		root, relative string
		want           error
	}{
		{root, "src", os.ErrNotExist},
		{root, "missing.txt", os.ErrNotExist},
		{filepath.Join(root, "missing-root"), "src/app.go", os.ErrNotExist},
	} {
		if _, _, _, err := store.OpenFile(tc.root, tc.relative); !errors.Is(err, tc.want) {
			t.Fatalf("OpenFile(%q, %q) error = %v, want %v", tc.root, tc.relative, err, tc.want)
		}
	}

	// A root that is a file cannot be opened as a workspace.
	if _, err := storage.OpenWorkspace(filepath.Join(root, ".env")); err == nil {
		t.Fatal("OpenWorkspace accepted a file")
	}
}

func TestWorkspaceResolve(t *testing.T) {
	root, secret := setupWorkspace(t)
	if err := os.Symlink("/", filepath.Join(root, "to-root")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "src"), filepath.Join(root, "abs-src")); err != nil {
		t.Fatal(err)
	}
	workspace, err := storage.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	for relative, want := range map[string]string{
		"src/app.go":     "src/app.go",
		"/src/app.go":    "src/app.go",
		"../src/app.go":  "src/app.go",
		"abs-src/app.go": "src/app.go",
		"":               ".",
		"src/../.env":    ".env",
	} {
		got, err := workspace.Resolve(relative)
		if err != nil || got != want {
			t.Fatalf("Resolve(%q) = %q, %v; want %q", relative, got, err, want)
		}
	}
	for relative, want := range map[string]error{
		"escape":      workspacefiles.ErrPathEscapesWorkspace,
		"to-root/etc": workspacefiles.ErrPathEscapesWorkspace,
		"missing.txt": os.ErrNotExist,
	} {
		if got, err := workspace.Resolve(relative); !errors.Is(err, want) {
			t.Fatalf("Resolve(%q) = %q, %v; want %v", relative, got, err, want)
		}
	}

	if _, _, err := workspace.OpenRegular("src"); !errors.Is(err, workspacefiles.ErrNotRegularFile) {
		t.Fatalf("OpenRegular(directory) error = %v", err)
	}
	if _, _, err := workspace.OpenRegular("missing.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("OpenRegular(missing) error = %v", err)
	}
	file, info, err := workspace.OpenRegular("src/app.go")
	if err != nil || info.Name() != "app.go" || !info.Mode().IsRegular() {
		t.Fatalf("OpenRegular = %v, %v", info, err)
	}
	_ = file.Close()
}
