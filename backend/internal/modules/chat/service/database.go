package service

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/storage"
)

// Database is the open conversation database: the chat repository and every
// capability the server reads from it. The run, usage, and push modules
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

// AppDatabases holds the two private stores. They never participate in
// workspace discovery, search, sharing, push notifications or chat routes.
type AppDatabases struct {
	Installed Database
	Futrx     Database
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

// OpenAppDatabases opens physically separate copies of the conversation schema.
func OpenAppDatabases(ctx context.Context, dataDir string) (*AppDatabases, error) {
	installed, err := OpenDatabase(ctx, filepath.Join(dataDir, chat.InstalledAppDir))
	if err != nil {
		return nil, fmt.Errorf("installed app conversations: %w", err)
	}
	futrx, err := OpenDatabase(ctx, filepath.Join(dataDir, chat.FutrxAppDir))
	if err != nil {
		installed.Close()
		return nil, fmt.Errorf("Futrx app conversations: %w", err)
	}
	return &AppDatabases{Installed: installed, Futrx: futrx}, nil
}

// Close releases both private stores and their process locks.
func (a *AppDatabases) Close() error {
	return errors.Join(a.Installed.Close(), a.Futrx.Close())
}

// MigrateAppDatabases upgrades existing app stores in the offline migration
// command. New installations create them on first startup.
func MigrateAppDatabases(ctx context.Context, dataDir string) error {
	for _, dir := range []string{chat.InstalledAppDir, chat.FutrxAppDir} {
		root := filepath.Join(dataDir, dir)
		version, err := storage.SchemaVersion(ctx, root)
		if err != nil {
			return err
		}
		if version == 0 {
			continue
		}
		if _, err := storage.Migrate(ctx, root, MigrationOptions{}); err != nil {
			return fmt.Errorf("migrate %s: %w", dir, err)
		}
	}
	return nil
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
