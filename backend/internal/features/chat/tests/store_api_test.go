package tests

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
)

// auditLog records the entries the chat service writes.
type auditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record keeps entry.
func (l *auditLog) Record(_ context.Context, entry coreaudit.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

// TestSchemaVersionReadsTheDatabaseWhileTheStoreIsOpen pins the read-only
// schema probe deployment uses: zero without a database, and the current
// version while the server holds the store.
func TestSchemaVersionReadsTheDatabaseWhileTheStoreIsOpen(t *testing.T) {
	root := t.TempDir()
	if version, err := storage.SchemaVersion(testContext, root); err != nil || version != 0 {
		t.Fatalf("no database: %d %v", version, err)
	}
	testStoreAt(t, root)
	if version, err := storage.SchemaVersion(testContext, root); err != nil || version != chat.CurrentSchemaVersion {
		t.Fatalf("open store: %d %v", version, err)
	}
	if status, err := storage.MigrationStatus(testContext, root); err != nil || status == "" {
		t.Fatalf("status: %q %v", status, err)
	}
}

// TestCopiedEventsKeepTheLastMessageTime pins that copied history is not
// new activity, while a new user message is.
func TestCopiedEventsKeepTheLastMessageTime(t *testing.T) {
	s := testStore(t)
	if _, err := s.Create(testContext, service.Meta{ID: "aaaa", CreatedAt: 100, LastMessageAt: 100}); err != nil {
		t.Fatal(err)
	}
	copied, err := s.AppendCopiedEvent(testContext, "aaaa", service.Event{T: 500, Type: "user", Text: "copied"})
	if err != nil || copied.Seq != 1 {
		t.Fatalf("copied event: %+v %v", copied, err)
	}
	if meta, err := s.Get(testContext, "aaaa"); err != nil || meta.LastMessageAt != 100 {
		t.Fatalf("copied event moved the last message time: %d %v", meta.LastMessageAt, err)
	}
	if _, err := s.AppendEvent(testContext, "aaaa", service.Event{T: 600, Type: "user", Text: "new"}); err != nil {
		t.Fatal(err)
	}
	if meta, err := s.Get(testContext, "aaaa"); err != nil || meta.LastMessageAt != 600 {
		t.Fatalf("new message did not move the last message time: %d %v", meta.LastMessageAt, err)
	}
}

// TestDeletingAForkedChatKeepsTheForksHistory deletes a chat a fork still
// reads from, then the fork, which frees every branch.
func TestDeletingAForkedChatKeepsTheForksHistory(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	appendEvents(t, s, "aaaa",
		service.Event{T: 10, Type: "user", Text: "inherited"},
		service.Event{T: 20, Type: "complete"})
	if _, err := s.ForkChat(testContext, "aaaa", service.Meta{ID: "bbbb", Title: "Fork"}, -1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForkChat(testContext, "aaaa", service.Meta{ID: "cccc"}, 99); err == nil {
		t.Fatal("fork past the end of history was accepted")
	}
	if err := s.Delete(testContext, "aaaa"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(testContext, "aaaa"); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("deleted chat: %v", err)
	}
	events, err := s.ReadEvents(testContext, "bbbb")
	if err != nil || len(events) != 2 || events[0].Text != "inherited" {
		t.Fatalf("fork after its parent was deleted: %+v %v", events, err)
	}
	if err := s.Delete(testContext, "bbbb"); err != nil {
		t.Fatal(err)
	}
	var branches int
	if err := s.DB().QueryRow("SELECT count(*) FROM branches").Scan(&branches); err != nil || branches != 0 {
		t.Fatalf("branches left after both chats were deleted: %d %v", branches, err)
	}
	if err := s.Delete(testContext, "NOT-HEX"); !errors.Is(err, chat.ErrInvalidID) {
		t.Fatalf("invalid id: %v", err)
	}
	if err := s.Verify(testContext); err != nil {
		t.Fatal(err)
	}
}

// TestTruncateEventsBeforeReturnsTheKeptEvents rewinds through the legacy
// truncation call.
func TestTruncateEventsBeforeReturnsTheKeptEvents(t *testing.T) {
	s := testStore(t)
	makeChat(t, s, "aaaa")
	appendEvents(t, s, "aaaa",
		service.Event{T: 10, Type: "user", Text: "kept"},
		service.Event{T: 20, Type: "user", Text: "dropped"})
	events, err := s.TruncateEventsBefore(testContext, "aaaa", 20)
	if err != nil || len(events) != 1 || events[0].Text != "kept" {
		t.Fatalf("kept events: %+v %v", events, err)
	}
	if _, err := s.TruncateEventsBefore(testContext, "aaaa", 0); !errors.Is(err, chat.ErrInvalidRewindTimestamp) {
		t.Fatalf("zero timestamp: %v", err)
	}
}

// TestServiceAuditsCreationAndDeletionAndReadsEvents pins the service's
// audit entries, its event reads, and the home folder uploads fall back to.
func TestServiceAuditsCreationAndDeletionAndReadsEvents(t *testing.T) {
	s := testStore(t)
	log := &auditLog{}
	home := t.TempDir()
	chats := service.New(s, nil, nil, service.WithAudit(log), service.WithHomeDir(home))
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	meta, err := chats.Create(ctx, service.CreateInput{Title: "Audited", Provider: chat.ProviderClaude})
	if err != nil {
		t.Fatal(err)
	}
	appendEvents(t, s, string(meta.ID), service.Event{T: 10, Type: "user", Text: "hello"})
	if events, err := chats.Events(ctx, meta.ID); err != nil || len(events) != 1 {
		t.Fatalf("events: %+v %v", events, err)
	}
	if _, err := chats.Events(ctx, "NOT-HEX"); !errors.Is(err, chat.ErrInvalidID) {
		t.Fatalf("invalid id: %v", err)
	}
	if target, err := chats.UploadTarget(ctx, meta.ID); err != nil || target != filepath.Join(home, ".uploads") {
		t.Fatalf("upload target without a working directory: %q %v", target, err)
	}
	if err := chats.Delete(ctx, meta.ID); err != nil {
		t.Fatal(err)
	}
	log.mu.Lock()
	defer log.mu.Unlock()
	if len(log.entries) != 2 || log.entries[0].Action != coreaudit.ActionChatCreate || log.entries[1].Action != coreaudit.ActionChatDelete ||
		log.entries[0].Target.ID != string(meta.ID) || log.entries[1].Target.Name != "Audited" {
		t.Fatalf("audit entries: %+v", log.entries)
	}
}
