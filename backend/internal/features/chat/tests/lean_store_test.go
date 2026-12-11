package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"

	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

func TestUpgradeRemovesSearchStorageAndPreservesHistory(t *testing.T) {
	root := t.TempDir()
	s, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	assertNoSearchTables := func(s *storage.Store) {
		t.Helper()
		var count int
		if err := s.DB().QueryRow("SELECT count(*) FROM sqlite_schema WHERE name='transcript_search' OR name GLOB 'transcript_search_*'").Scan(&count); err != nil || count != 0 {
			t.Fatalf("found %d search tables or shadow tables: %v", count, err)
		}
	}
	assertNoSearchTables(s)
	makeChat(t, s, "aaaa")
	appendEvents(t, s, "aaaa", service.Event{Type: "user", Text: "recoverableword"})
	if _, err = s.DB().Exec(`CREATE VIRTUAL TABLE transcript_search USING fts5(text);
 INSERT INTO transcript_search VALUES('stale cache');
 UPDATE branches SET search_seq=1, search_pending_json='{"parts":[{"text":"stale cache"}]}'`); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := storage.UpgradeSchema(testContext, root, nil); err != nil {
			t.Fatal(err)
		}
	}
	s, err = storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hits, err := s.SearchTranscript(testContext, "aaaa", "recoverableword", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("saved history after migration: %+v %v", hits, err)
	}
	assertNoSearchTables(s)
	var pending string
	var cursor int64
	if err := s.DB().QueryRow("SELECT search_seq, search_pending_json FROM branches").Scan(&cursor, &pending); err != nil || cursor != 0 || pending != "{}" {
		t.Fatalf("retained search state: %d %q %v", cursor, pending, err)
	}
}

func TestMissingEventsTableStillFailsStartup(t *testing.T) {
	root := t.TempDir()
	s, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err = s.DB().Exec("DROP TABLE events"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if broken, err := storage.New(root); err == nil {
		broken.Close()
		t.Fatal("missing authoritative history was silently recreated")
	}
}

func TestInvalidEventDoesNotAdvanceHistory(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	if _, err := s.AppendEvent(testContext, "aaaa", service.Event{Type: "tool_use_start", Input: json.RawMessage(`{"broken":`)}); err == nil {
		t.Fatal("invalid JSON was accepted")
	}
	event, err := s.AppendEvent(testContext, "aaaa", service.Event{Type: "user", Text: "valid"})
	if err != nil || event.Seq != 1 {
		t.Fatalf("failed append advanced the sequence: %d, %v", event.Seq, err)
	}
}

func TestConcurrentConversationsReadWhileStreaming(t *testing.T) {
	s := testStore(t)
	const conversations = 8
	const messages = 40
	for i := 0; i < conversations; i++ {
		makeChat(t, s, fmt.Sprintf("a%03d", i))
	}
	var workers sync.WaitGroup
	for i := 0; i < conversations; i++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			id := service.ID(fmt.Sprintf("a%03d", index))
			for j := 0; j < messages; j++ {
				_, err := s.AppendEvent(testContext, id, service.Event{Type: "assistant_text", TurnID: "one", MessageID: "message", Text: "stream "})
				if err != nil {
					t.Error(err)
					return
				}
				if j%10 == 0 {
					page, err := s.ReadTranscriptPage(testContext, id, service.TranscriptPageQuery{Limit: 1})
					if err != nil || page.LastSeq < int64(j+1) {
						t.Errorf("streaming page: seq %d, %v", page.LastSeq, err)
						return
					}
				}
			}
		}(i)
	}
	workers.Wait()
	for i := 0; i < conversations; i++ {
		page, err := s.ReadEventsPage(testContext, service.ID(fmt.Sprintf("a%03d", i)), service.EventPageQuery{Limit: 100})
		if err != nil || len(page.Events) != messages || page.LastSeq != messages {
			t.Fatalf("conversation %d: %d events, seq %d, %v", i, len(page.Events), page.LastSeq, err)
		}
	}
}
