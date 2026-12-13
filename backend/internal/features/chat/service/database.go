package service

import (
	"context"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat/storage"
)

// Database is the open conversation database: the chat repository and every
// capability the server reads from it. The run, usage, and push features
// still read and write chats through it rather than through the chat
// service, so the wiring holds one; it opens only through OpenDatabase.
type Database interface {
	Repository
	CopiedEventAppender
	TranscriptEventSource
	TranscriptEventWindowSource
	TranscriptReader
	TranscriptSearchSource
	BranchForker
	BranchRewinder
	ConversationRuntime
	// Close releases the database and its process lock.
	Close() error
}

// ImportProgress is a committed checkpoint of the legacy chat import.
type ImportProgress = storage.ImportProgress

// MigrationOptions tunes the legacy chat import.
type MigrationOptions = storage.MigrationOptions

// MigrationResult is what a chat migration did.
type MigrationResult = storage.MigrationResult

var _ Database = (*storage.Store)(nil)

// OpenDatabase opens the conversation database in dataDir. It refuses a
// database that still needs remote migrate-chats, and releases the lock
// when it does.
func OpenDatabase(ctx context.Context, dataDir string) (Database, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init chat store: %w", err)
	}
	if err := store.EnsureRuntimeReady(ctx, dataDir); err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("conversation migration required: %w", err)
	}
	return store, nil
}

// Migrate upgrades the conversation database in dataDir and imports the
// legacy JSONL chat files into it, for remote migrate-chats. The backend must
// be stopped.
func Migrate(ctx context.Context, dataDir string, options MigrationOptions) (MigrationResult, error) {
	return storage.Migrate(ctx, dataDir, options)
}

// MigrationStatus reports the conversation migration's state in dataDir
// without changing anything, for remote storage-status.
func MigrationStatus(ctx context.Context, dataDir string) (string, error) {
	return storage.MigrationStatus(ctx, dataDir)
}

// SchemaVersion reports the conversation database schema in dataDir, for
// remote storage-schema.
func SchemaVersion(ctx context.Context, dataDir string) (int, error) {
	return storage.SchemaVersion(ctx, dataDir)
}
