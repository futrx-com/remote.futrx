package tests

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
)

func TestStoreKeepsRunStateInPrivateFiles(t *testing.T) {
	dataDir := t.TempDir()
	store := storage.New(dataDir)
	if _, err := store.Record(); !errors.Is(err, server.ErrNoRun) {
		t.Fatalf("Record before any run = %v, want ErrNoRun", err)
	}
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	record := service.RunRecord{Target: "0.2", UpdateKind: server.UpdateKindApplication, StartedAt: 1, StartedBy: "admin@example.com", PID: 7}
	if err := store.SaveRecord(record); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveProgress(service.Progress{Phase: "preparing", UpdatedAt: 2}); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Record(); err != nil || got != record {
		t.Fatalf("Record = %+v, %v, want %+v", got, err, record)
	}
	if info, err := os.Stat(statePath(dataDir, "")); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("state dir = %v, %v, want mode 0700", info, err)
	}
	for _, name := range []string{server.RunFile, server.ProgressFile, server.LogFile} {
		if info, err := os.Stat(statePath(dataDir, name)); err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s = %v, %v, want mode 0600", name, info, err)
		}
	}

	// Reset clears the previous run and empties its log.
	writeDone(t, statePath(dataDir, server.DoneFile), 0, 3)
	if err := os.WriteFile(statePath(dataDir, server.LogFile), []byte("old run"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Record(); !errors.Is(err, server.ErrNoRun) {
		t.Fatalf("Record after Reset = %v, want ErrNoRun", err)
	}
	if _, err := store.Done(); err == nil {
		t.Fatal("done marker survived Reset")
	}
	if _, err := store.Progress(); err == nil {
		t.Fatal("progress survived Reset")
	}
	if log := store.Log(); log.Text != "" {
		t.Fatalf("log after Reset = %q, want empty", log.Text)
	}
}

func TestStoreLogReportsOnlyTheTail(t *testing.T) {
	dataDir := t.TempDir()
	store := storage.New(dataDir)
	if err := store.Reset(); err != nil {
		t.Fatal(err)
	}
	tail := strings.Repeat("b", server.LogTailBytes)
	if err := os.WriteFile(statePath(dataDir, server.LogFile), []byte("aaaa"+tail), 0o600); err != nil {
		t.Fatal(err)
	}
	if log := store.Log(); log.Text != tail || log.UpdatedAt == 0 {
		t.Fatalf("log = %d bytes starting %q at %d, want the last %d bytes", len(log.Text), log.Text[:4], log.UpdatedAt, server.LogTailBytes)
	}
	if missing := storage.New(t.TempDir()).Log(); missing != (service.RunLog{}) {
		t.Fatalf("missing log = %+v, want empty", missing)
	}
}

// TestStoreResetFailsWhenAPreviousRunFileCannotBeCleared checks that Reset
// never reports a clean slate while a previous run's file survives: a stale
// run.json would be taken for the new run, and a stale done.json would make
// the new run look finished at once.
func TestStoreResetFailsWhenAPreviousRunFileCannotBeCleared(t *testing.T) {
	for _, name := range []string{server.RunFile, server.DoneFile, server.ProgressFile} {
		t.Run(name, func(t *testing.T) {
			dataDir := t.TempDir()
			store := storage.New(dataDir)
			if err := store.Reset(); err != nil {
				t.Fatal(err)
			}
			obstruct(t, statePath(dataDir, name))
			if err := store.Reset(); err == nil {
				t.Fatalf("Reset succeeded with %s still in place", name)
			}
		})
	}
}
