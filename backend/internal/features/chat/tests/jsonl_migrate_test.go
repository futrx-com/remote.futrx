package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"

	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func legacyChat(t testing.TB, root, id, meta, events string) {
	t.Helper()
	dir := filepath.Join(root, "chats", id)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0600); err != nil {
		t.Fatal(err)
	}
	if events != "<missing>" {
		if err := os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(events), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func BenchmarkChatImport(b *testing.B) {
	for _, size := range []int{128, 768 * 1024} {
		b.Run(fmt.Sprintf("tool-output-%dB", size), func(b *testing.B) {
			const chats, turns, chunks = 8, 32, 64
			var events strings.Builder
			output := strings.Repeat("z", size)
			for turn := range turns {
				fmt.Fprintf(&events, `{"type":"user","turnId":"t%d","text":"hello"}`+"\n", turn)
				fmt.Fprintf(&events, `{"type":"tool_use_end","turnId":"t%d","output":"%s"}`+"\n", turn, output)
				for range chunks {
					fmt.Fprintf(&events, `{"type":"assistant_text","turnId":"t%d","text":"some streamed text"}`+"\n", turn)
				}
				fmt.Fprintf(&events, `{"type":"complete","turnId":"t%d"}`+"\n", turn)
			}
			b.SetBytes(int64(chats * events.Len()))
			for b.Loop() {
				b.StopTimer()
				root := b.TempDir()
				for chatIndex := range chats {
					id := fmt.Sprintf("%012x", chatIndex+1)
					legacyChat(b, root, id, fmt.Sprintf(`{"id":%q}`, id), events.String())
				}
				b.StartTimer()
				result, err := storage.Migrate(b.Context(), root, storage.MigrationOptions{})
				if err != nil || result.Events != chats*turns*(chunks+3) {
					b.Fatalf("migrated %d events: %v", result.Events, err)
				}
			}
		})
	}
}

func TestMigrationResumesWithoutDuplicatesAndPreservesRawHistory(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	meta := `{"id":"abcd","title":"Migration","provider":"claude","accountId":"account","sessions":{"claude":"claude-native","codex":"codex-native"},"createdAt":1,"lastMessageAt":4,"projectId":"project","unknown":{"keep":true}}`
	legacyChat(t, root, "abcd", meta, "{\"type\":\"user\",\"t\":1,\"text\":\"hello\",\"unknown\":\"preserved\"}\n{\"seq\":7,\"type\":\"assistant_text\",\"t\":2,\"text\":\"hi\"}\n{\"type\":\"complete\",\"t\":3}\n")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(filepath.Join(root, "transcript-index.sqlite")+suffix, []byte("obsolete"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	interrupted := errors.New("interrupted")
	_, err := storage.Migrate(ctx, root, storage.MigrationOptions{BatchEvents: 1, Progress: func(p storage.ImportProgress) error {
		if p.EventCount == 1 {
			return interrupted
		}
		return nil
	}})
	if !errors.Is(err, interrupted) {
		t.Fatalf("got %v", err)
	}
	if status, err := storage.MigrationStatus(ctx, root); err != nil || status != "importing" {
		t.Fatalf("status %q: %v", status, err)
	}
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureRuntimeReady(ctx, root); err == nil {
		t.Fatal("incomplete migration allowed runtime")
	}
	var count int
	if err := store.DB().QueryRow(`SELECT count(*) FROM events`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	store.Close()
	result, err := storage.Migrate(ctx, root, storage.MigrationOptions{BatchEvents: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result.Chats != 1 || result.Events != 3 || result.AlreadyComplete {
		t.Fatalf("result %+v", result)
	}
	store, err = storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.EnsureRuntimeReady(ctx, root); err != nil {
		t.Fatal(err)
	}
	events, err := store.ReadEvents(ctx, "abcd")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Seq != 1 || events[1].Seq != 7 || events[2].Seq != 8 {
		t.Fatalf("events %+v", events)
	}
	var storedMeta, raw, state, native string
	var through int64
	if err := store.DB().QueryRow(`SELECT meta_json FROM chats WHERE id='abcd'`).Scan(&storedMeta); err != nil {
		t.Fatal(err)
	}
	if storedMeta != meta {
		t.Fatal("metadata changed")
	}
	if err := store.DB().QueryRow(`SELECT raw_json FROM events WHERE seq=1`).Scan(&raw); err != nil || !strings.Contains(raw, "preserved") {
		t.Fatalf("raw=%s err=%v", raw, err)
	}
	if err := store.DB().QueryRow(`SELECT json_extract(value,'$.nativeSessionId'),json_extract(value,'$.historyThroughSeq'),json_extract(value,'$.state') FROM chats,json_each(chats.sessions_json) WHERE chats.id='abcd'`).Scan(&native, &through, &state); err != nil {
		t.Fatal(err)
	}
	if native != "claude-native" || through != 8 || state != "legacy_assumed" {
		t.Fatalf("native=%s through=%d state=%s", native, through, state)
	}
	if err := store.DB().QueryRow(`SELECT count(*) FROM chats,json_each(chats.sessions_json) WHERE chats.id='abcd'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("session count=%d err=%v", count, err)
	}
	store.Close()
	result, err = storage.Migrate(ctx, root, storage.MigrationOptions{})
	if err != nil || !result.AlreadyComplete {
		t.Fatalf("rerun %+v %v", result, err)
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(filepath.Join(root, "transcript-index.sqlite") + suffix); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("obsolete projection remains")
		}
	}
	if _, err := os.Stat(filepath.Join(root, "chats", "abcd", "events.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("verified duplicate after subsequent upgrade: %v", err)
	}
}

func TestMigrationRejectsInvalidSources(t *testing.T) {
	for _, tc := range []struct{ name, meta, events, want string }{
		{"identity", `{"id":"dcba"}`, "", "does not match"},
		{"missingIdentity", `{"title":"missing"}`, "", "does not match"},
		{"metadata", `{"id":`, "", "metadata"},
		{"tail", `{"id":"abcd"}`, "{\"type\":\"user\"}\n{\"type\":", "malformed event"},
		{"null", `{"id":"abcd"}`, "null\n", "no type"},
		{"sequence", `{"id":"abcd"}`, "{\"type\":\"user\",\"seq\":2}\n{\"type\":\"complete\",\"seq\":2}\n", "does not follow"},
		{"missingHistory", `{"id":"abcd","createdAt":1,"lastMessageAt":2}`, "<missing>", "missing events"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			legacyChat(t, root, "abcd", tc.meta, tc.events)
			_, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{BatchEvents: 1})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if status, _ := storage.MigrationStatus(context.Background(), root); status == "complete" {
				t.Fatal("invalid import marked complete")
			}
		})
	}
}

func TestMigrationAllowsEmptyChatAndFreshInstall(t *testing.T) {
	for _, withChat := range []bool{false, true} {
		root := t.TempDir()
		if withChat {
			legacyChat(t, root, "abcd", `{"id":"abcd","createdAt":1,"lastMessageAt":1}`, "<missing>")
		}
		if _, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{}); err != nil {
			t.Fatal(err)
		}
		if status, err := storage.MigrationStatus(context.Background(), root); err != nil || status != "complete" {
			t.Fatalf("%q %v", status, err)
		}
	}
}

func TestMigrationRejectsSourceChangesAfterCheckpoint(t *testing.T) {
	root := t.TempDir()
	legacyChat(t, root, "abcd", `{"id":"abcd"}`, "{\"type\":\"user\",\"text\":\"one\"}\n{\"type\":\"complete\"}\n")
	_, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{BatchEvents: 1, Progress: func(storage.ImportProgress) error { return errors.New("stop") }})
	if err == nil {
		t.Fatal("not interrupted")
	}
	path := filepath.Join(root, "chats", "abcd", "events.jsonl")
	stat, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "one", "two", 1))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{}); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatalf("same-size changed source accepted: %v", err)
	}
}

func TestImporterRefusesLiveStoreAndRuntimeRefusesUnmigratedData(t *testing.T) {
	root := t.TempDir()
	legacyChat(t, root, "abcd", `{"id":"abcd"}`, "")
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.EnsureRuntimeReady(context.Background(), root); err == nil {
		t.Fatal("runtime ignored legacy source")
	}
	if _, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{}); err == nil || !strings.Contains(err.Error(), "already open") {
		t.Fatalf("import bypassed lock: %v", err)
	}
}

func TestMigrationDoesNotOverwriteLiveSQLiteOnSubsequentUpgrade(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{}); err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, service.Meta{ID: "abcd", Title: "New SQLite chat"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(ctx, "abcd", service.Event{Type: "user", Text: "new"}); err != nil {
		t.Fatal(err)
	}
	store.Close()
	result, err := storage.Migrate(ctx, root, storage.MigrationOptions{})
	if err != nil || !result.AlreadyComplete {
		t.Fatalf("%+v %v", result, err)
	}
	store, err = storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	events, err := store.ReadEvents(ctx, "abcd")
	if err != nil || len(events) != 1 || events[0].Text != "new" {
		t.Fatalf("events %+v: %v", events, err)
	}
}

func TestMigrationValidatesImportedContentBeforeCutover(t *testing.T) {
	for _, statement := range []string{
		`UPDATE events SET raw_json='{"type":"user","text":"tampered"}' WHERE seq=1`,
		`UPDATE events SET payload_json='{"seq":1,"type":"user","text":"tampered"}' WHERE seq=1`,
		`UPDATE chats SET meta_json='{"id":"abcd","title":"tampered"}'`,
	} {
		t.Run(statement, func(t *testing.T) {
			root := t.TempDir()
			ctx := context.Background()
			legacyChat(t, root, "abcd", `{"id":"abcd"}`, "{\"type\":\"user\",\"text\":\"original\"}\n{\"type\":\"complete\"}\n")
			_, err := storage.Migrate(ctx, root, storage.MigrationOptions{BatchEvents: 1, Progress: func(storage.ImportProgress) error { return errors.New("interrupt") }})
			if err == nil {
				t.Fatal("not interrupted")
			}
			store, err := storage.New(root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.DB().Exec(statement); err != nil {
				t.Fatal(err)
			}
			store.Close()
			if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{}); err == nil || !strings.Contains(err.Error(), "validation failed") {
				t.Fatalf("tampered import accepted: %v", err)
			}
			if status, _ := storage.MigrationStatus(ctx, root); status == "complete" {
				t.Fatal("tampered import marked complete")
			}
		})
	}
}

func TestImportedConversationCanBeDeleted(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	legacyChat(t, root, "abcd", `{"id":"abcd"}`, "{\"type\":\"user\",\"text\":\"remove\"}\n")
	if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{}); err != nil {
		t.Fatal(err)
	}
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.Delete(ctx, "abcd"); err != nil {
		t.Fatal(err)
	}
}

func TestQAVerifierChecksMigratedHistoryAndUnchangedBackup(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	ctx := context.Background()
	root := t.TempDir()
	const changed = `{"type":"complete","extra":"legacy"}`
	legacyChat(t, root, "abcd", `{"id":"abcd","provider":"claude","sessions":{"claude":"session"}}`, strings.Join([]string{
		`{"seq":1,"t":1,"type":"user","text":"original"}`,
		`{"seq":2,"t":2,"type":"assistant_text","text":"reply"}`,
		changed,
	}, "\n"))
	stop := errors.New("interrupt after first batch")
	if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{BatchEvents: 1, Progress: func(storage.ImportProgress) error { return stop }}); !errors.Is(err, stop) {
		t.Fatalf("interrupt import: %v", err)
	}
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	// Model a checkpoint written by 0.39.0, which stored both copies.
	if _, err := store.DB().Exec("UPDATE events SET raw_json=payload_json WHERE seq=1"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{}); err != nil {
		t.Fatal(err)
	}
	store, err = storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	var matches int
	if err := store.DB().QueryRow(`SELECT count(*) FROM events WHERE
		(seq=1 AND raw_json=payload_json) OR (seq=2 AND raw_json IS NULL) OR (seq=3 AND raw_json=?)`, []byte(changed)).Scan(&matches); err != nil || matches != 3 {
		t.Fatalf("mixed import representations: matches=%d err=%v", matches, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join("..", "..", "..", "..", "..", "infra", "qa", "verify-conversation-migration.py")
	output, err := exec.Command(python, script, "--data-dir", root).CombinedOutput()
	if err != nil {
		t.Fatalf("QA verification: %s: %v", output, err)
	}
	if !strings.Contains(string(output), `"events": 3`) || strings.Contains(string(output), "original") {
		t.Fatalf("unexpected verification output: %s", output)
	}
	path := filepath.Join(root, "chats", "abcd", "events.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(python, script, "--data-dir", root).Run(); err == nil {
		t.Fatal("QA verifier accepted changed backup")
	}
}

func TestMigrationPersistsSenderFieldsForHandoff(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "new import"
		if existing {
			name = "completed SQLite without legacy files"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			const id = "abcd"
			const user = `{"type":"user","turnId":"one","text":"old question"}`
			legacyChat(t, root, id, `{"id":"abcd"}`, strings.Join([]string{
				user,
				`{"type":"assistant_text","turnId":"one","text":"answer"}`,
				`{"type":"tool_use_start","turnId":"one","provider":"kimi","accountId":"other"}`,
				`{"type":"complete","turnId":"one","provider":"claude","accountId":"alice","usage":{"model":"a"}}`,
				`{"type":"user","turnId":"two","text":"unknown sender"}`,
				`{"type":"complete","turnId":"two"}`,
				`{"type":"user","turnId":"three","provider":"codex","model":"selected"}`,
				`{"type":"complete","turnId":"three","provider":"codex","accountId":"bob","usage":{"model":"reported"}}`,
			}, "\n")+"\n")
			if _, err := storage.Migrate(ctx, root, storage.MigrationOptions{BatchEvents: 1}); err != nil {
				t.Fatal(err)
			}
			store, err := storage.New(root)
			if err != nil {
				t.Fatal(err)
			}
			if existing {
				// Reproduce a completed v2 installation predating this column.
				if _, err := store.DB().Exec("ALTER TABLE events DROP COLUMN sender_fields"); err != nil {
					t.Fatal(err)
				}
				if err := store.Close(); err != nil {
					t.Fatal(err)
				}
				if err := os.RemoveAll(filepath.Join(root, "chats")); err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 2; i++ {
					result, err := storage.Migrate(ctx, root, storage.MigrationOptions{})
					if err != nil || !result.AlreadyComplete {
						t.Fatalf("rerun %d: %+v, %v", i, result, err)
					}
				}
				store, err = storage.New(root)
				if err != nil {
					t.Fatal(err)
				}
			}
			defer store.Close()
			var raw, canonical string
			var patched int
			if err := store.DB().QueryRow(`SELECT raw_json,payload_json,(SELECT count(*) FROM events WHERE sender_fields IS NOT NULL) FROM events WHERE seq=1`).Scan(&raw, &canonical, &patched); err != nil {
				t.Fatal(err)
			}
			if raw != user || strings.Contains(canonical, "provider") || patched != 3 {
				t.Fatalf("unexpected event or backfill count: %q, %q, %d", raw, canonical, patched)
			}
			prepared, err := store.PrepareRun(ctx, service.RunPreparation{ChatID: id, RunID: "handoff", Provider: "codex"})
			if err != nil {
				t.Fatal(err)
			}
			if src := prepared.Source; src == nil || src.Provider != "kimi" || src.AccountID != "other" || src.Model != "" || src.SessionID != "" || len(prepared.History.Records) != 0 {
				t.Fatalf("cross-provider handoff used incorrect provenance: %+v", src)
			}
			// The giver's own recovery path still reads migrated portable rows.
			prepared, err = store.PrepareRun(ctx, service.RunPreparation{ChatID: id, RunID: "recover", Provider: "kimi", AccountID: "other"})
			if err != nil {
				t.Fatal(err)
			}
			records := prepared.History.Records
			if len(records) != 5 || records[0].Provider != "claude" || records[0].AccountID != "alice" || records[0].Model != "a" ||
				records[1].Provider != "claude" || records[1].AccountID != "alice" || records[2].Provider != "kimi" ||
				records[2].AccountID != "other" || records[3].Provider != "" || records[4].Model != "selected" || records[4].AccountID != "bob" {
				t.Fatalf("unexpected portable history: %+v", records)
			}
		})
	}
}
