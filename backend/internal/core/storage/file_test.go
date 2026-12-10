package storage_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/storage"
)

func TestReplaceFileWritesAndReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, content := range []string{"first", "second"} {
		if err := storage.ReplaceFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != content {
			t.Fatalf("content = %q, %v; want %q", got, err, content)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
	assertOnlyFile(t, filepath.Dir(path), "settings.json")
}

func TestReplaceFileWithKeepsTheOldFileWhenWritingFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.jsonl")
	if err := storage.ReplaceFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("encode failed")
	err := storage.ReplaceFileWith(path, 0o600, func(w io.Writer) error {
		_, _ = w.Write([]byte("half"))
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the write error", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "old" {
		t.Fatalf("content = %q, want the old file untouched", got)
	}
	assertOnlyFile(t, filepath.Dir(path), "ledger.jsonl")
}

// assertOnlyFile fails unless dir holds exactly one file named name, so no
// temporary file was left behind.
func assertOnlyFile(t *testing.T, dir, name string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != name {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("files = %v, want only %s", names, name)
	}
}

// The folder must already exist; ReplaceFile does not create it and leaves
// nothing behind.
func TestReplaceFileFailsWhenTheFolderIsMissing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	if err := storage.ReplaceFile(filepath.Join(dir, "settings.json"), []byte("x"), storage.FileMode); err == nil {
		t.Fatal("ReplaceFile into a missing folder succeeded")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the missing folder was created: %v", err)
	}
}

// When the final rename fails, the error says so and the temporary file is
// removed.
func TestReplaceFileCleansUpWhenTheRenameFails(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "taken")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := storage.ReplaceFile(target, []byte("x"), storage.FileMode)
	if err == nil || !strings.Contains(err.Error(), "replace taken") {
		t.Fatalf("err = %v, want a rename error naming the file", err)
	}
	assertOnlyFile(t, dir, "taken")
}

// The shared modes keep feature data private to the service.
func TestModesArePrivate(t *testing.T) {
	if storage.DirMode != 0o700 || storage.FileMode != 0o600 {
		t.Fatalf("DirMode = %o, FileMode = %o; want 700 and 600", storage.DirMode, storage.FileMode)
	}
}

func TestSyncDirFlushesAnExistingFolder(t *testing.T) {
	if err := storage.SyncDir(t.TempDir()); err != nil {
		t.Fatalf("SyncDir = %v, want nil", err)
	}
}

func TestSyncDirFailsWhenTheFolderIsMissing(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if err := storage.SyncDir(missing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SyncDir = %v, want a not-exist error", err)
	}
}
