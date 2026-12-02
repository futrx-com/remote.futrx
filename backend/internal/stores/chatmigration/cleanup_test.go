package chatmigration

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

func TestUpdateCleansSourcesOnlyAfterCompletedImport(t *testing.T) {
	root := t.TempDir()
	ctx := t.Context()
	update := Options{CleanupCompletedSources: true}
	legacyChat(t, root, "abcd", `{"id":"abcd"}`, `{"type":"user","text":"imported"}`)
	legacyChat(t, root, "bcde", `{"id":"bcde"}`, "<missing>")
	dir := filepath.Join(root, "chats", "abcd")
	extra := filepath.Join(dir, "keep.json")
	if err := os.WriteFile(extra, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("interrupt")
	if _, err := Run(ctx, root, Options{CleanupCompletedSources: true, BatchEvents: 1, Progress: func(sqlitechat.ImportProgress) error { return stop }}); !errors.Is(err, stop) {
		t.Fatalf("interrupt import: %v", err)
	}
	for _, opts := range []Options{update, {}} {
		result, err := Run(ctx, root, opts)
		if err != nil || result.CleanupWarning != "" {
			t.Fatalf("migration: %+v %v", result, err)
		}
		for _, name := range []string{"meta.json", "events.jsonl"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
				t.Fatalf("source disappeared before next update: %v", err)
			}
		}
	}
	store, err := sqlitechat.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(ctx, "abcd", servicechat.Event{Type: "user", Text: "after cutover"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, "bcde"); err != nil {
		t.Fatal(err)
	}
	store.Close()
	for range 2 {
		result, err := Run(ctx, root, update)
		if err != nil || !result.AlreadyComplete || result.CleanupWarning != "" {
			t.Fatalf("cleanup: %+v %v", result, err)
		}
	}
	for _, path := range []string{filepath.Join(dir, "meta.json"), filepath.Join(dir, "events.jsonl"), filepath.Join(root, "chats", "bcde")} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected %s to be removed: %v", path, err)
		}
	}
	if data, err := os.ReadFile(extra); err != nil || string(data) != "unrelated" {
		t.Fatalf("unrelated file changed: %v", err)
	}
	store, err = sqlitechat.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	events, err := store.ReadEvents(ctx, "abcd")
	if err != nil || len(events) != 2 || events[0].Text != "imported" || events[1].Text != "after cutover" {
		t.Fatalf("SQLite history changed: %v", err)
	}
}

func TestCleanupRetriesWithoutRemovingChangedSources(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	for _, id := range []string{"abcd", "bcde"} {
		legacyChat(t, root, id, `{"id":"`+id+`"}`, `{"type":"user"}`)
	}
	if _, err := Run(ctx, root, Options{}); err != nil {
		t.Fatal(err)
	}
	_, manifest, err := discover(root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlitechat.New(root)
	if err != nil {
		t.Fatal(err)
	}
	err = prepareCleanup(ctx, store.DB(), root, manifest)
	store.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "chats", "abcd", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "chats", "bcde", "events.jsonl")
	if err := os.WriteFile(path, []byte("new content"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := Run(ctx, root, Options{CleanupCompletedSources: true})
	if err != nil || !result.AlreadyComplete || result.CleanupWarning == "" {
		t.Fatalf("retry: %+v %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(root, "chats", "abcd")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("interrupted cleanup did not finish: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "new content" {
		t.Fatalf("replaced source changed: %v", err)
	}
}

func TestCleanupSkipsChangedManifestAndSymlinkedSources(t *testing.T) {
	for _, change := range []string{"changed", "symlink"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			chats := filepath.Join(root, "chats")
			legacyChat(t, root, "abcd", `{"id":"abcd"}`, `{"type":"user"}`)
			if _, err := Run(t.Context(), root, Options{}); err != nil {
				t.Fatal(err)
			}
			if change == "symlink" {
				other := filepath.Join(t.TempDir(), "original")
				if err := os.Rename(chats, other); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, chats); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(filepath.Join(chats, "abcd", "meta.json"), []byte(`{"id":"abcd","title":"changed"}`), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := Run(t.Context(), root, Options{CleanupCompletedSources: true})
			if err != nil || result.CleanupWarning == "" {
				t.Fatalf("cleanup: %+v %v", result, err)
			}
			if _, err := os.Stat(filepath.Join(chats, "abcd", "events.jsonl")); err != nil {
				t.Fatal(err)
			}
		})
	}
}
