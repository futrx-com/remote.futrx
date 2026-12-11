package storage

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// CleanupResult counts the legacy event files the cleanup removed and kept.
type CleanupResult struct {
	RemovedFiles  int   `json:"removedFiles"`
	RemovedBytes  int64 `json:"removedBytes"`
	RetainedFiles int   `json:"retainedFiles"`
}

// The importer has already verified both stores and committed the receipt.
// Match the frozen source to that receipt before unlinking it.
func cleanImportedEvents(ctx context.Context, root string, db *sql.DB) (*CleanupResult, error) {
	var imported, hasFlag bool
	err := db.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM conversation_migration WHERE id=1 AND status='complete' AND source_manifest!='fresh'),
		EXISTS(SELECT 1 FROM pragma_table_info('conversation_migration') WHERE name='legacy_events_checked')`).Scan(&imported, &hasFlag)
	if err != nil || !imported {
		return nil, err
	}
	if hasFlag {
		var done bool
		if err := db.QueryRowContext(ctx, "SELECT legacy_events_checked FROM conversation_migration WHERE id=1").Scan(&done); err != nil || done {
			return nil, err
		}
	}

	result := &CleanupResult{}
	err = cleanEventsDirectory(ctx, filepath.Join(root, "chats"), db, result)
	if err != nil {
		// Filesystem errors leave cleanup pending. The ordinary upgrade can
		// still use any disk space already recovered.
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			log.Printf("Legacy event cleanup deferred after removing %d files: %v", result.RemovedFiles, err)
			return result, nil
		}
		return result, err
	}
	if !hasFlag {
		if _, err := db.ExecContext(ctx, "ALTER TABLE conversation_migration ADD COLUMN legacy_events_checked INTEGER NOT NULL DEFAULT 0"); err != nil {
			return result, err
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE conversation_migration SET legacy_events_checked=1 WHERE id=1")
	return result, err
}

// cleanEventsDirectory checks each chat folder under path against its import
// receipt. File errors are collected so the other chats are still checked.
func cleanEventsDirectory(ctx context.Context, path string, db *sql.DB, result *CleanupResult) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return err
	}
	chats, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer chats.Close()
	entries, err := fs.ReadDir(chats.FS(), ".")
	if err != nil {
		return err
	}
	log.Print("Checking legacy event files against completed import receipts")
	var fileErrors error
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() || !service.ValidID(service.ID(entry.Name())) {
			continue
		}
		dir, err := chats.OpenRoot(entry.Name())
		if err == nil {
			err = cleanChatEvents(ctx, db, entry.Name(), dir, result)
			dir.Close()
		}
		if err != nil {
			var pathErr *fs.PathError
			if !errors.As(err, &pathErr) {
				return err
			}
			fileErrors = errors.Join(fileErrors, err)
		}
	}
	log.Printf("Legacy event cleanup removed %d files (%d bytes) and retained %d unverified files", result.RemovedFiles, result.RemovedBytes, result.RetainedFiles)
	return fileErrors
}

// cleanChatEvents removes the chat's events.jsonl when its completed import
// receipt still matches the file, and syncs the folder.
func cleanChatEvents(ctx context.Context, db *sql.DB, id string, dir *os.Root, result *CleanupResult) error {
	const filename = "events.jsonl"
	info, err := dir.Lstat(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	result.RetainedFiles++
	if !info.Mode().IsRegular() {
		return nil
	}

	// Imported payloads are immutable in Remote. A rewind creates a new branch,
	// and deleting the chat removes its receipt. The last imported event is
	// one lookup in the (branch_id, seq) index, even after new events arrive.
	var fingerprint string
	err = db.QueryRowContext(ctx, `SELECT i.fingerprint
		FROM conversation_imports i JOIN chats c ON c.id=i.chat_id JOIN branches b ON b.id=i.branch_id AND b.chat_id=c.id
		WHERE i.chat_id=? AND i.status='complete' AND i.byte_offset=? AND b.last_seq>=i.last_seq
		  AND ((i.event_count=0 AND i.last_seq=0) OR
		       (i.event_count>0 AND i.last_seq>0 AND EXISTS (
		            SELECT 1 FROM events e WHERE e.branch_id=i.branch_id AND e.seq=i.last_seq)))`, id, info.Size()).Scan(&fingerprint)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	meta, err := dir.Lstat("meta.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !meta.Mode().IsRegular() || meta.Size() > 4*1024*1024 {
		return err
	}
	rawMeta, err := dir.ReadFile("meta.json")
	if err != nil {
		return err
	}
	// Match the file identity at the point of removal.
	current, err := dir.Lstat(filename)
	if err != nil || sourceFingerprint(rawMeta, current) != fingerprint {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := dir.Remove(filename); err != nil {
		return err
	}
	result.RemovedFiles++
	result.RemovedBytes += info.Size()
	result.RetainedFiles--
	// Persist the unlink before recording that cleanup finished.
	parent, err := dir.Open(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
