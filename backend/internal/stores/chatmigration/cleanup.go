package chatmigration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

type CleanupResult struct {
	RemovedFiles  int   `json:"removedFiles"`
	RemovedBytes  int64 `json:"removedBytes"`
	RetainedFiles int   `json:"retainedFiles"`
}

// The importer has already verified both stores and committed the receipt.
// Recheck the frozen source identity and the current SQLite history before unlinking.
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
	log.Print("Verifying legacy events against imported SQLite history before removing duplicate files")
	var fileErrors error
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.IsDir() || !servicechat.ValidID(servicechat.ID(entry.Name())) {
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

	var branch, fingerprint string
	var count, last int64
	var hashState []byte
	err = db.QueryRowContext(ctx, `SELECT i.branch_id,i.fingerprint,i.event_count,i.last_seq,i.hash_state
		FROM conversation_imports i JOIN chats c ON c.id=i.chat_id JOIN branches b ON b.id=i.branch_id AND b.chat_id=c.id
		WHERE i.chat_id=? AND i.status='complete' AND i.byte_offset=? AND b.last_seq>=i.last_seq`, id, info.Size()).
		Scan(&branch, &fingerprint, &count, &last, &hashState)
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
	if err != nil || sourceFingerprint(rawMeta, info) != fingerprint {
		return err
	}
	match, err := matchesImportedHistory(ctx, db, branch, count, last, hashState)
	if err != nil || !match {
		return err
	}

	// Reading a long history can take time. Verify the identity of the
	// directory entry again immediately before unlinking it.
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

func matchesImportedHistory(ctx context.Context, db *sql.DB, branch string, count, last int64, state []byte) (bool, error) {
	expected := sha256.New()
	if err := expected.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		return false, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT seq,coalesce(raw_json,payload_json) FROM events
		WHERE branch_id=? AND seq<=? ORDER BY seq`, branch, last)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	h := sha256.New()
	var seen, seq int64
	for rows.Next() {
		var raw sql.RawBytes
		if err := rows.Scan(&seq, &raw); err != nil {
			return false, err
		}
		sqlitechat.HashImportEvent(h, seq, raw)
		seen++
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return seen == count && seq == last && bytes.Equal(h.Sum(nil), expected.Sum(nil)), nil
}
