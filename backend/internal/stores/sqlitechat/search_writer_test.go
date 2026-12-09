package sqlitechat

import (
	"context"
	"errors"
	"testing"
	"time"

	chat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

func TestChatCreationInterruptsAndResumesSearch(t *testing.T) {
	for _, name := range []string{"create", "fork"} {
		t.Run(name, func(t *testing.T) {
			s := testStore(t)
			makeChat(t, s, "aaaa")
			appendEvents(t, s, "aaaa", chat.Event{Type: "user", Text: "findme"})

			// Keep the first index transaction in a real SQLite statement after
			// inserting its FTS document. The retry can finish after all three creates.
			_, err := s.db.Exec(`CREATE TRIGGER delay_search BEFORE UPDATE OF search_seq ON branches
 WHEN (SELECT count(*) FROM chats WHERE id IN ('bbbb','cccc','dddd')) < 3 BEGIN
 SELECT (WITH RECURSIVE spin(x) AS (VALUES(0) UNION ALL SELECT x+1 FROM spin)
 SELECT count(*) FROM spin); END;`)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			probe, err := s.db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer probe.Close()
			if _, err := probe.ExecContext(ctx, "PRAGMA busy_timeout=0"); err != nil {
				t.Fatal(err)
			}
			searchDone := make(chan error, 1)
			go func() {
				hits, err := s.SearchTranscript(ctx, "aaaa", "findme", 10)
				if err == nil && len(hits) != 1 {
					err = errors.New("resumed search missed its document")
				}
				searchDone <- err
			}()
			// Observe SQLite's writer lock, rather than relying on a sleep to
			// guess when the search has actually taken the transaction.
			for {
				_, err := probe.ExecContext(ctx, "BEGIN IMMEDIATE")
				var sqliteErr *sqlite.Error
				if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_BUSY {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := probe.ExecContext(ctx, "ROLLBACK"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(time.Millisecond)
			}
			creates := make(chan error, 3)
			for _, id := range []chat.ID{"bbbb", "cccc", "dddd"} {
				go func() {
					var err error
					if name == "fork" {
						_, err = s.ForkChat(ctx, "aaaa", chat.Meta{ID: id}, -1)
					} else {
						_, err = s.Create(ctx, chat.Meta{ID: id})
					}
					creates <- err
				}()
			}
			for range 3 {
				if err := <-creates; err != nil {
					t.Fatal(err)
				}
			}
			if err := <-searchDone; err != nil {
				t.Fatal(err)
			}
			var docs int
			if err := s.db.QueryRow("SELECT count(*) FROM transcript_search").Scan(&docs); err != nil || docs != 1 {
				t.Fatalf("expected one committed document, got %d (%v)", docs, err)
			}
		})
	}
}
