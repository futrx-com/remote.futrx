package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"

	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// Model a store that already upgraded to 0.41.1: the old search table is
// gone, its pages are reusable, and there is no space-reclamation receipt.
func releasedSearchFixture(t *testing.T) (root, digest string, fileSize int64) {
	t.Helper()
	root = t.TempDir()
	s, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.EnsureRuntimeReady(testContext, root); err != nil {
		t.Fatal(err)
	}
	makeChat(t, s, "aaaa")
	appendEvents(t, s, "aaaa", service.Event{Type: "user", Text: "preserve this message"})
	if _, err := s.DB().Exec(`ALTER TABLE conversation_migration DROP COLUMN search_space_reclaimed;
 CREATE TABLE old_search_copy(body BLOB); INSERT INTO old_search_copy VALUES(zeroblob(4194304)); DROP TABLE old_search_copy`); err != nil {
		t.Fatal(err)
	}
	digest, err = canonicalSchemaDigest(testContext, s.DB())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(root, chat.DatabaseFile))
	if err != nil {
		t.Fatal(err)
	}
	return root, digest, st.Size()
}

func TestReclaimDefersThenShrinksExistingDatabaseOnce(t *testing.T) {
	root, digest, originalSize := releasedSearchFixture(t)
	path := filepath.Join(root, chat.DatabaseFile)
	lowSpace := storage.WithAvailableDiskSpace(func(string) (int64, error) { return 1, nil })
	low, err := storage.UpgradeSchema(testContext, root, nil, lowSpace)
	deferred := low.SpaceReclaim
	if err != nil || deferred == nil || deferred.Status != "deferred_insufficient_space" || deferred.AvailableBytes != 1 || deferred.RequiredBytes <= 1 {
		t.Fatalf("low space: %+v %v", deferred, err)
	}
	if st, err := os.Stat(path); err != nil || st.Size() != originalSize {
		t.Fatalf("deferral changed source: %v %v", st, err)
	}

	// Simulate an interrupted copy. The next offline invocation should clean
	// it up and retry from the original, even with a partial rollback journal.
	for _, suffix := range []string{"", "-journal"} {
		if err := os.WriteFile(path+".reclaiming"+suffix, []byte("incomplete"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := storage.UpgradeSchema(testContext, root, nil)
	r := result.SpaceReclaim
	if err != nil || r == nil || r.Status != "complete" || r.ReclaimedBytes < 3<<20 {
		t.Fatalf("retry: %+v %v", r, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() != originalSize-r.ReclaimedBytes || st.Mode().Perm() != 0600 {
		t.Fatalf("installed database: %v %v", st, err)
	}
	s, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := canonicalSchemaDigest(testContext, s.DB())
	if err != nil || got != digest {
		t.Fatalf("canonical data changed: %s, %v", got, err)
	}
	var receipt int
	if err := s.DB().QueryRow("SELECT search_space_reclaimed FROM conversation_migration WHERE id=1").Scan(&receipt); err != nil || receipt != 1 {
		t.Fatalf("receipt %d: %v", receipt, err)
	}
	if _, err := s.DB().Exec("CREATE TABLE later(v); INSERT INTO later VALUES(zeroblob(1048576)); DROP TABLE later"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := storage.UpgradeSchema(testContext, root, nil)
	if err != nil || again.SpaceReclaim != nil {
		t.Fatalf("repeated completed work: %+v %v", again, err)
	}
}

func TestReclaimSkipsFreshInstallAndKeepsSourceOnVerificationFailure(t *testing.T) {
	t.Run("fresh", func(t *testing.T) {
		root := t.TempDir()
		s, err := storage.New(root)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := s.EnsureRuntimeReady(testContext, root); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec("CREATE TABLE later(v); INSERT INTO later VALUES(zeroblob(1048576)); DROP TABLE later"); err != nil {
			t.Fatal(err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
		result, err := storage.UpgradeSchema(testContext, root, nil)
		if err != nil || result.SpaceReclaim != nil {
			t.Fatalf("fresh install: %+v %v", result, err)
		}
	})
	t.Run("verification", func(t *testing.T) {
		root, _, _ := releasedSearchFixture(t)
		path := filepath.Join(root, chat.DatabaseFile)
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec("PRAGMA foreign_keys=OFF; CREATE TABLE invalid_reference(id TEXT REFERENCES chats(id)); INSERT INTO invalid_reference VALUES('missing')"); err != nil {
			t.Fatal(err)
		}
		if err = db.Close(); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := storage.UpgradeSchema(context.Background(), root, nil); err == nil {
			t.Fatal("accepted invalid compact copy")
		}
		after, err := os.Stat(path)
		if err != nil || !os.SameFile(before, after) {
			t.Fatal("replaced the original on failure")
		}
		if _, err = os.Stat(path + ".reclaiming"); !os.IsNotExist(err) {
			t.Fatalf("staged copy remains: %v", err)
		}
	})
}
