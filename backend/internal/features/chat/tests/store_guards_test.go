package tests

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
)

// The store's guard rails: what it refuses, and how it bounds what a caller
// asks for.

func TestStoreRefusesInvalidAndMissingChats(t *testing.T) {
	s := testStore(t)
	if _, err := s.Create(testContext, service.Meta{ID: "NOT-HEX"}); !errors.Is(err, chat.ErrInvalidID) {
		t.Fatalf("create: %v", err)
	}
	makeChat(t, s, "aaaa")
	if _, err := s.ForkChat(testContext, "aaaa", service.Meta{ID: "NOT-HEX"}, -1); !errors.Is(err, chat.ErrInvalidID) {
		t.Fatalf("fork: %v", err)
	}
	for name, read := range map[string]func(service.ID) error{
		"get":     func(id service.ID) error { _, err := s.Get(testContext, id); return err },
		"events":  func(id service.ID) error { _, err := s.ReadEvents(testContext, id); return err },
		"version": func(id service.ID) error { _, err := s.HistoryVersion(testContext, id); return err },
	} {
		if err := read("NOT-HEX"); !errors.Is(err, chat.ErrInvalidID) {
			t.Fatalf("%s of an invalid id: %v", name, err)
		}
		if err := read("deadbeef"); !errors.Is(err, chat.ErrNotFound) {
			t.Fatalf("%s of a missing chat: %v", name, err)
		}
	}
}

func TestEventReadsBoundWhatTheyReturn(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	events := make([]service.Event, 0, 1100)
	for i := range 1100 {
		events = append(events, service.Event{T: int64(i + 1), Type: "user", Text: fmt.Sprintf("turn %d", i)})
	}
	if err := s.AppendStreamEvents(testContext, "aaaa", events); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ limit, want int }{{0, 200}, {5000, 1000}, {7, 7}} {
		page, err := s.ReadEventsPage(testContext, "aaaa", service.EventPageQuery{Limit: tc.limit})
		if err != nil || len(page.Events) != tc.want || !page.HasMore || page.LastSeq != 1100 {
			t.Fatalf("page limit %d: %d events, more %v, %v", tc.limit, len(page.Events), page.HasMore, err)
		}
	}
	// Every user event starts a turn, so the window counts events. It holds
	// one turn more than its limit (20 by default, at most 100), which tells
	// the transcript whether older turns remain.
	for _, tc := range []struct {
		before    int64
		limit     int
		want      int
		lastEvent int64
	}{{0, 0, 21, 1100}, {0, 500, 101, 1100}, {6, 3, 4, 5}} {
		window, err := s.ReadTranscriptEventWindow(testContext, "aaaa", tc.before, tc.limit)
		if err != nil || len(window.Events) != tc.want || window.Events[len(window.Events)-1].Seq != tc.lastEvent {
			t.Fatalf("window before %d limit %d: %d events, %v", tc.before, tc.limit, len(window.Events), err)
		}
	}
	page, err := s.ReadTranscriptPage(testContext, "aaaa", service.TranscriptPageQuery{
		Limit: constants.MaxChatTranscriptTurnLimit + 50, ByteLimit: constants.MaxChatTranscriptByteLimit * 2,
	})
	if err != nil || len(page.Turns) != constants.MaxChatTranscriptTurnLimit || !page.HasMore {
		t.Fatalf("transcript over the limits: %d turns, more %v, %v", len(page.Turns), page.HasMore, err)
	}
}

func TestTranscriptContentPagesAToolInputAndRefusesBadReferences(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	input, _ := json.Marshal(map[string]string{"q": strings.Repeat("x", constants.ChatTranscriptInlineFieldBytes)})
	appendEvents(t, s, "aaaa",
		service.Event{T: 1, Type: "user", TurnID: "one", Text: "look"},
		service.Event{T: 2, Type: "tool_use_start", TurnID: "one", ID: "tool-1", Name: "lookup", Input: input})
	page, err := s.ReadTranscriptPage(testContext, "aaaa", service.TranscriptPageQuery{})
	if err != nil || len(page.Turns) != 1 {
		t.Fatalf("page: %+v %v", page, err)
	}
	var preview struct {
		Truncated  bool   `json:"truncated"`
		ContentRef string `json:"contentRef"`
	}
	for _, event := range page.Turns[0].Events {
		if event.Type == "tool_use_start" {
			_ = json.Unmarshal(event.Input, &preview)
		}
	}
	if !preview.Truncated || preview.ContentRef == "" {
		t.Fatalf("oversized input was not cut to a preview: %+v", preview)
	}
	content, err := s.ReadTranscriptContent(testContext, "aaaa", preview.ContentRef, 0, constants.MaxChatTranscriptContentPageBytes*4)
	if err != nil || !content.Complete || content.Content != string(input) {
		t.Fatalf("tool input: %d bytes, complete %v, %v", len(content.Content), content.Complete, err)
	}

	branch, err := s.HistoryVersion(testContext, "aaaa")
	if err != nil {
		t.Fatal(err)
	}
	reference := func(kind, key string) string {
		raw, _ := json.Marshal(map[string]any{"b": branch, "s": 2, "k": kind, "f": key})
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	for name, id := range map[string]string{
		"too long":          strings.Repeat("a", 8193),
		"not base64":        "!!!",
		"unknown field":     reference("unknown", ""),
		"non-numeric index": reference("collaboration_tool_input", "first"),
		"another branch":    base64.RawURLEncoding.EncodeToString([]byte(`{"b":"elsewhere","s":2,"k":"tool_input"}`)),
	} {
		if _, err := s.ReadTranscriptContent(testContext, "aaaa", id, 0, 0); !errors.Is(err, chat.ErrTranscriptContentNotFound) {
			t.Fatalf("%s reference: %v", name, err)
		}
	}
}

func TestTranscriptSearchBoundsItsQueryAndPage(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	for i := range 120 {
		appendEvents(t, s, "aaaa", service.Event{T: int64(i + 1), Type: "user", TurnID: fmt.Sprintf("t%d", i), Text: fmt.Sprintf("needle %d", i)})
	}
	if hits, err := s.SearchTranscript(testContext, "aaaa", "   ", 10); err != nil || hits == nil || len(hits) != 0 {
		t.Fatalf("blank query: %v %v", hits, err)
	}
	if _, err := s.SearchTranscript(testContext, "aaaa", strings.Repeat("a", 4097), 10); err == nil {
		t.Fatal("a query over 4096 bytes was accepted")
	}
	for _, tc := range []struct{ limit, want int }{{0, 30}, {500, 100}} {
		if hits, err := s.SearchTranscript(testContext, "aaaa", "needle", tc.limit); err != nil || len(hits) != tc.want {
			t.Fatalf("limit %d: %d hits, %v", tc.limit, len(hits), err)
		}
	}
}

func TestRunStatePreconditions(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	appendEvents(t, s, "aaaa", service.Event{T: 1, Type: "user", Text: "hello"})
	if _, err := s.PrepareRun(testContext, service.RunPreparation{ChatID: "aaaa", Provider: chat.ProviderClaude}); err == nil {
		t.Fatal("a run without an ID was prepared")
	}
	beyond := int64(5)
	if _, err := s.PrepareRun(testContext, service.RunPreparation{ChatID: "aaaa", RunID: "run", Provider: chat.ProviderClaude, ThroughSeq: &beyond}); err == nil {
		t.Fatal("a history boundary past the branch was accepted")
	}
	run, err := s.PrepareRun(testContext, service.RunPreparation{ChatID: "aaaa", RunID: "run", Provider: chat.ProviderClaude})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RecordRunInput(testContext, run.RunReference, ""); err == nil {
		t.Fatal("input without a delivery method was recorded")
	}
	if err := s.AcceptRunInput(testContext, run.RunReference, service.InputAcceptance{}); err == nil {
		t.Fatal("acceptance without evidence was recorded")
	}
	// Callbacks for a chat deleted meanwhile are ignored.
	if err := s.Delete(testContext, "aaaa"); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptRunInput(testContext, run.RunReference, service.InputAcceptance{Evidence: "late"}); err != nil {
		t.Fatalf("late acceptance for a deleted chat: %v", err)
	}
}

func TestImportRefusesChangedSourcesAndUnverifiedChats(t *testing.T) {
	s := testStore(t)
	if err := s.BeginImport(testContext, "manifest"); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginImport(testContext, "other manifest"); err == nil {
		t.Fatal("a changed source manifest was accepted")
	}
	meta := service.Meta{ID: "aaaa", Title: "Imported"}
	raw, _ := json.Marshal(meta)
	p, err := s.BeginImportChat(testContext, meta, raw, "fingerprint")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginImportChat(testContext, meta, raw, "changed"); err == nil {
		t.Fatal("a changed chat source was accepted")
	}
	stale := p
	stale.EventCount = 5
	if err := s.ImportEventBatch(testContext, stale, []storage.ImportEvent{{Event: service.Event{Type: "user", Text: "x"}, Raw: []byte(`{"type":"user","text":"x"}`)}}); err == nil {
		t.Fatal("a batch not following its checkpoint was committed")
	}
	if err := s.FinishImportChat(testContext, meta, raw, p, "not the checksum"); err == nil {
		t.Fatal("a chat whose checksum does not match was finished")
	}
	if err := s.CompleteImport(testContext); err == nil {
		t.Fatal("the import completed with an unfinished chat")
	}
	if err := s.Delete(testContext, "aaaa"); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteImport(testContext); err != nil {
		t.Fatal(err)
	}
	if done, err := s.MigrationComplete(testContext); err != nil || !done {
		t.Fatalf("complete: %v %v", done, err)
	}
	if err := s.BeginImport(testContext, "manifest"); err == nil {
		t.Fatal("an import began after completion")
	}
}

func TestStoreRefusesDatabasesItCannotRunOn(t *testing.T) {
	t.Run("unversioned", func(t *testing.T) {
		root := t.TempDir()
		db, err := sql.Open("sqlite", filepath.Join(root, chat.DatabaseFile))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.Exec("CREATE TABLE unrelated(v)"); err != nil {
			t.Fatal(err)
		}
		db.Close()
		if s, err := storage.New(root); err == nil || !strings.Contains(err.Error(), "unversioned nonempty") {
			if s != nil {
				s.Close()
			}
			t.Fatalf("unversioned database: %v", err)
		}
	})
	t.Run("without sender fields", func(t *testing.T) {
		root := t.TempDir()
		s, err := storage.New(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.DB().Exec("ALTER TABLE events DROP COLUMN sender_fields"); err != nil {
			t.Fatal(err)
		}
		s.Close()
		if s, err := storage.New(root); err == nil || !strings.Contains(err.Error(), "requires migration") {
			if s != nil {
				s.Close()
			}
			t.Fatalf("database without sender fields: %v", err)
		}
	})
}

func TestMigrationRefusesUnexpectedLegacyFiles(t *testing.T) {
	legacyChat := func(t *testing.T, root, id string) string {
		t.Helper()
		dir := filepath.Join(root, "chats", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"id":"`+id+`","title":"Legacy"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	for name, setup := range map[string]func(t *testing.T, root string){
		"a file among the chats": func(t *testing.T, root string) {
			legacyChat(t, root, "aaaa")
			if err := os.WriteFile(filepath.Join(root, "chats", "notes.txt"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"oversized metadata": func(t *testing.T, root string) {
			dir := legacyChat(t, root, "aaaa")
			if err := os.WriteFile(filepath.Join(dir, "meta.json"), make([]byte, 4*1024*1024+1), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"events that are not a file": func(t *testing.T, root string) {
			dir := legacyChat(t, root, "aaaa")
			if err := os.Mkdir(filepath.Join(dir, "events.jsonl"), 0o700); err != nil {
				t.Fatal(err)
			}
		},
		"an event over the record limit": func(t *testing.T, root string) {
			dir := legacyChat(t, root, "aaaa")
			line := `{"type":"user","text":"` + strings.Repeat("x", chat.MaxImportRecordBytes) + `"}` + "\n"
			if err := os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(line), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			setup(t, root)
			if _, err := storage.Migrate(testContext, root, storage.MigrationOptions{}); err == nil {
				t.Fatal("migration accepted the legacy files")
			}
		})
	}
}

func TestMigrationReportsItsProgressAndStatus(t *testing.T) {
	root := t.TempDir()
	if status, err := storage.MigrationStatus(testContext, root); err != nil || status != "legacy" {
		t.Fatalf("status without a database: %q %v", status, err)
	}
	for _, id := range []string{"aaaa", "bbbb"} {
		dir := filepath.Join(root, "chats", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"id":"`+id+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var reports [][2]int
	result, err := storage.Migrate(context.Background(), root, storage.MigrationOptions{
		ChatsImported: func(done, total int) { reports = append(reports, [2]int{done, total}) },
	})
	if err != nil || result.Chats != 2 {
		t.Fatalf("migration: %+v %v", result, err)
	}
	if fmt.Sprint(reports) != "[[0 2] [1 2] [2 2]]" {
		t.Fatalf("progress reports: %v", reports)
	}
	if status, err := storage.MigrationStatus(testContext, root); err != nil || status != "complete" {
		t.Fatalf("status after the migration: %q %v", status, err)
	}
}
