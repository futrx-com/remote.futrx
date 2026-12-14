package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"
)

// backupSchemaDatabase retains the path after creation, even when a later
// backup or durability check fails, so the upgrade result names the artifact.
func backupSchemaDatabase(ctx context.Context, root string, db *sql.DB) (string, error) {
	// SQLite performs the backup, including committed WAL contents. Never copy
	// just the main file of an open WAL database.
	backup, err := os.CreateTemp(root, "conversations.before-v2-"+time.Now().UTC().Format("20060102T150405")+"-*.sqlite")
	if err != nil {
		return "", err
	}
	path := backup.Name()
	if err = backup.Close(); err != nil {
		return path, err
	}
	if err := writeVerifiedCopy(ctx, db, path, ""); err != nil {
		return path, fmt.Errorf("back up conversations: %w", err)
	}
	return path, syncPath(root)
}

// The caller supplies a private empty file. Verification uses SQLite to read
// the copy, including committed WAL contents. Sync it before publishing it.
func writeVerifiedCopy(ctx context.Context, db *sql.DB, path, receipt string) error {
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", path); err != nil {
		return err
	}
	dest, err := openSchemaDatabase(path, receipt == "")
	if err != nil {
		return err
	}
	if receipt != "" {
		// Publish a single main file, with the receipt committed into it.
		_, err = dest.ExecContext(ctx, "PRAGMA journal_mode=DELETE;"+receipt)
	}
	if err == nil {
		err = verifySchemaDatabase(ctx, dest)
	}
	if err = errors.Join(err, dest.Close()); err != nil {
		return err
	}
	return syncPath(path)
}

// syncPath flushes the file or folder at path to disk.
func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}
