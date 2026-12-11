package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"

	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineUpgradeCleansOnlyVerifiedLegacyEventsOnce(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	const event = "{\"seq\":6,\"type\":\"user\",\"text\":\"old\",\"extra\":true}\n"
	ids := []string{"aaaa", "bbbb", "cccc", "dddd", "eeee", "ffff", "abcd", "abce"}
	for _, id := range ids {
		history := event
		if id == "abce" {
			history = ""
		}
		legacyChat(t, root, id, fmt.Sprintf(`{"id":%q}`, id), history)
	}
	if r, err := storage.Migrate(ctx, root, storage.MigrationOptions{}); err != nil || r.LegacyEvents != nil {
		t.Fatalf("initial import: %+v %v", r, err)
	}
	path := func(id, name string) string { return filepath.Join(root, "chats", id, name) }
	for _, id := range ids {
		if _, err := os.Stat(path(id, "events.jsonl")); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.AppendEvent(ctx, "aaaa", service.Event{Type: "user", Text: "after import"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, "bbbb"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB().Exec(`ALTER TABLE conversation_migration DROP COLUMN legacy_events_checked;
		ALTER TABLE conversation_migration DROP COLUMN search_space_reclaimed;
		CREATE TABLE dropped(v); INSERT INTO dropped VALUES(zeroblob(1048576)); DROP TABLE dropped;
		DELETE FROM events WHERE branch_id=(SELECT branch_id FROM conversation_imports WHERE chat_id='dddd')`); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("cccc", "events.jsonl"), []byte(event[:len(event)-1]+" "), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path("eeee", "meta.json"), []byte(`{"id":"eeee","title":"changed"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path("ffff", "events.jsonl"), path("ffff", "saved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("saved", path("ffff", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	// A previous interrupted pass already removed this verified file.
	if err := os.Remove(path("abcd", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	result, err := storage.Migrate(ctx, root, storage.MigrationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c := result.LegacyEvents
	if c == nil || c.RemovedFiles != 2 || c.RemovedBytes != int64(len(event)) || c.RetainedFiles != 5 {
		t.Fatalf("cleanup result: %+v", c)
	}
	if result.SchemaUpgrade == nil || result.SchemaUpgrade.SpaceReclaim == nil || result.SchemaUpgrade.SpaceReclaim.Status != "complete" {
		t.Fatalf("compaction: %+v", result.SchemaUpgrade)
	}
	for _, id := range []string{"aaaa", "abce"} {
		if _, err := os.Stat(path(id, "events.jsonl")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("verified archive for %s: %v", id, err)
		}
	}
	for _, id := range ids {
		if _, err := os.Stat(path(id, "meta.json")); err != nil {
			t.Fatal(err)
		}
		if id != "aaaa" && id != "abcd" && id != "abce" {
			if _, err := os.Lstat(path(id, "events.jsonl")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got, err := os.ReadFile(path("ffff", "saved")); err != nil || string(got) != event {
		t.Fatalf("symlink target changed: %v", err)
	}
	again, err := storage.Migrate(ctx, root, storage.MigrationOptions{})
	if err != nil || again.LegacyEvents != nil || again.SchemaUpgrade != nil {
		t.Fatalf("repeated completed maintenance: %+v %v", again, err)
	}
	store, err = storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	got, err := store.ReadEvents(ctx, "aaaa")
	if err != nil || len(got) != 2 || got[0].Text != "old" || got[1].Text != "after import" {
		t.Fatalf("retained history: %+v %v", got, err)
	}
}
