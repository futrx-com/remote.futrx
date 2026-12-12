package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// MigrationOptions tunes the JSONL import: its batch sizes and the progress
// callbacks.
type MigrationOptions struct {
	BatchEvents int
	BatchBytes  int
	// Progress runs after a committed checkpoint. Cancellation is safe here.
	Progress      func(ImportProgress) error
	ChatsImported func(done, total int)
}

// MigrationResult is what a migration did: chats and events imported, the
// legacy event files cleaned, and the schema upgrade.
type MigrationResult struct {
	Chats           int                  `json:"chats"`
	Events          int64                `json:"events"`
	AlreadyComplete bool                 `json:"alreadyComplete"`
	LegacyEvents    *CleanupResult       `json:"legacyEvents,omitempty"`
	SchemaUpgrade   *SchemaUpgradeResult `json:"schemaUpgrade,omitempty"`
}

// Migrate converts the frozen legacy chat files in root (chats/<id>/meta.json
// and events.jsonl) into the SQLite store, after upgrading its schema. Native
// harness state is deliberately untouched. It must execute while the backend
// is stopped. The store's exclusive lease also rejects concurrent new-version
// servers and importers.
func Migrate(ctx context.Context, root string, options MigrationOptions) (result MigrationResult, err error) {
	upgrade, err := UpgradeSchema(ctx, root, func(db *sql.DB) error {
		var cleanupErr error
		result.LegacyEvents, cleanupErr = cleanImportedEvents(ctx, root, db)
		return cleanupErr
	})
	if err != nil {
		return result, err
	}
	if upgrade.FromVersion != upgrade.ToVersion || upgrade.SpaceReclaim != nil {
		result.SchemaUpgrade = &upgrade
	}
	if options.BatchEvents <= 0 {
		options.BatchEvents = 128
	}
	if options.BatchBytes <= 0 {
		options.BatchBytes = 4 * 1024 * 1024
	}
	store, err := New(root)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, store.Close()) }()
	complete, err := store.MigrationComplete(ctx)
	if err != nil {
		return result, err
	}
	if complete {
		result.AlreadyComplete = true
		return result, removeLegacyProjection(root)
	}
	sources, manifest, err := discover(root)
	if err != nil {
		return result, err
	}
	if err := store.BeginImport(ctx, manifest); err != nil {
		return result, err
	}
	if options.ChatsImported != nil {
		options.ChatsImported(0, len(sources))
	}
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		p, err := importChat(ctx, store, src, options)
		if err != nil {
			return result, fmt.Errorf("migrate chat %s: %w", src.id, err)
		}
		result.Chats++
		result.Events += p.EventCount
		if options.ChatsImported != nil {
			options.ChatsImported(result.Chats, len(sources))
		}
	}
	// Recheck the complete source set, including files already imported by a
	// previous attempt. Stat includes ctime/inode so same-size replacements and
	// edits that restore mtime still invalidate a checkpoint.
	_, currentManifest, err := discover(root)
	if err != nil {
		return result, err
	}
	if currentManifest != manifest {
		return result, errors.New("legacy source changed during migration; backend must remain stopped")
	}
	if err := store.CompleteImport(ctx); err != nil {
		return result, err
	}
	return result, removeLegacyProjection(root)
}

// removeLegacyProjection removes the old transcript index database.
func removeLegacyProjection(root string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(filepath.Join(root, "transcript-index.sqlite") + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
