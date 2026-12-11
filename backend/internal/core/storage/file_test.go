package storage_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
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
