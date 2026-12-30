// Package database opens the one SQLite file and brings its tables up to date.
package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite" // The driver, written in Go, so nothing has to be compiled for this machine.
)

func open(file string, readOnly bool) (*sql.DB, error) {
	options := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "cache_size(-2000)"}}
	if readOnly {
		options.Set("mode", "ro")
		options.Add("_pragma", "query_only(1)")
	} else {
		options.Add("_pragma", "journal_mode(WAL)")
		options.Add("_pragma", "synchronous(NORMAL)")
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: file, RawQuery: options.Encode()}).String())
	if err != nil {
		return nil, err
	}
	// Few connections keep memory low. Each has its own page cache.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(1)
	return db, db.Ping()
}

// Open opens the database and creates it if it does not exist.
func Open(file string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return nil, err
	}
	handle, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	handle.Close()
	db, err := open(file, false)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS migrations (
		owner TEXT NOT NULL, name TEXT NOT NULL, checksum TEXT NOT NULL, applied_at TEXT NOT NULL,
		PRIMARY KEY (owner, name)
	) STRICT`)
	return db, err
}

// OpenReadOnly opens it so that nothing can be changed.
func OpenReadOnly(file string) (*sql.DB, error) {
	return open(file, true)
}

type step struct{ name, checksum, text string }

// Migrate runs the .sql files an owner has not run yet, in order of name, each completely or not at all.
// A backup is made before the first change to a database that already holds something.
func Migrate(ctx context.Context, db *sql.DB, backups, owner string, files fs.FS) error {
	pending, err := pendingSteps(ctx, db, owner, files)
	if err != nil || len(pending) == 0 {
		return err
	}
	if err := backUpOnce(ctx, db, backups); err != nil {
		return fmt.Errorf("backup before changing %s: %w", owner, err)
	}
	for _, step := range pending {
		if err := apply(ctx, db, owner, step); err != nil {
			return fmt.Errorf("%s %s: %w", owner, step.name, err)
		}
	}
	return nil
}

func pendingSteps(ctx context.Context, db *sql.DB, owner string, files fs.FS) ([]step, error) {
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var pending []step
	for _, name := range names {
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(text)
		checksum := hex.EncodeToString(sum[:])
		var saved string
		err = db.QueryRowContext(ctx, "SELECT checksum FROM migrations WHERE owner = ? AND name = ?", owner, name).Scan(&saved)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			pending = append(pending, step{name, checksum, string(text)})
		case err != nil:
			return nil, err
		case saved != checksum:
			return nil, fmt.Errorf("%s: %s already ran and was changed afterwards. Put it back and add a new file with the next number", owner, name)
		}
	}
	return pending, nil
}

func apply(ctx context.Context, db *sql.DB, owner string, step step) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, step.text); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO migrations (owner, name, checksum, applied_at) VALUES (?, ?, ?, ?)",
		owner, step.name, step.checksum, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return tx.Commit()
}

// One start of the app makes one backup, however many parts have changes.
func backUpOnce(ctx context.Context, db *sql.DB, folder string) error {
	var changes int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM migrations").Scan(&changes); err != nil || changes == 0 {
		return err
	}
	if newest, err := newestOf(folder, BeforeChange); err != nil || time.Since(newest) < time.Minute {
		return err
	}
	_, err := Backup(ctx, db, folder, BeforeChange)
	return err
}
