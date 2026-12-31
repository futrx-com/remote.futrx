package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Kind says why a copy was made. Each kind keeps its own number of copies.
type Kind struct {
	name string
	keep int
}

// The kinds of copies.
var (
	Daily        = Kind{"daily", 7}
	Manual       = Kind{"manual", 5}
	BeforeChange = Kind{"before-change", 5}
	replaced     = Kind{"replaced", 3}
)

func (k Kind) fileName() string {
	return k.name + "-" + time.Now().UTC().Format("2006-01-02-150405.000") + ".db"
}

// Backup writes a complete copy while the app keeps running, removes the oldest ones of its kind, and returns its name.
func Backup(ctx context.Context, db *sql.DB, folder string, kind Kind) (string, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	name := kind.fileName()
	file := filepath.Join(folder, name)
	// Written under another name first, so a copy that was cut off is never taken for a good one.
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", file+".part"); err != nil {
		return "", errors.Join(err, os.RemoveAll(file+".part"))
	}
	if err := errors.Join(os.Chmod(file+".part", 0o600), os.Rename(file+".part", file)); err != nil {
		return "", err
	}
	return name, forgetOld(folder, kind)
}

func copies(folder, kind string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(folder, kind+"-*.db"))
	sort.Slice(files, func(a, b int) bool { return modified(files[a]).After(modified(files[b])) })
	return files, err
}

func forgetOld(folder string, kind Kind) error {
	files, err := copies(folder, kind.name)
	if err != nil {
		return err
	}
	for _, old := range files[min(kind.keep, len(files)):] {
		if err := os.Remove(old); err != nil {
			return err
		}
	}
	return nil
}

func newestOf(folder string, kind Kind) (time.Time, error) {
	files, err := copies(folder, kind.name)
	if err != nil || len(files) == 0 {
		return time.Time{}, err
	}
	return modified(files[0]), nil
}

// NewestBackup says when the last copy was made. It is zero if there is none.
func NewestBackup(folder string) (time.Time, error) {
	var newest time.Time
	for _, kind := range []Kind{Daily, Manual, BeforeChange} {
		made, err := newestOf(folder, kind)
		if err != nil {
			return newest, err
		}
		if made.After(newest) {
			newest = made
		}
	}
	return newest, nil
}

func modified(file string) time.Time {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// Restore puts a copy in place of the database, which is kept among the backups. The app must not be running.
func Restore(ctx context.Context, file, folder, from string) error {
	if err := inspect(ctx, from); err != nil {
		return fmt.Errorf("%s can't be used, so nothing was changed: %w", from, err)
	}
	next := file + ".new"
	if err := copyFile(from, next); err != nil {
		return errors.Join(err, os.RemoveAll(next))
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	// The newest changes can still be in the file next to it, so both move together.
	old := filepath.Join(folder, replaced.fileName())
	for _, ending := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(file+ending, old+ending); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(next, file)
}

// Makes sure it is a healthy database of an app like this one.
func inspect(ctx context.Context, file string) error {
	if _, err := os.Stat(file); err != nil {
		return err
	}
	db, err := OpenReadOnly(file)
	if err != nil {
		return err
	}
	defer db.Close()
	var answer string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&answer); err != nil {
		return err
	}
	if answer != "ok" {
		return fmt.Errorf("it is damaged: %s", answer)
	}
	var steps int
	return db.QueryRowContext(ctx, "SELECT count(*) FROM migrations").Scan(&steps)
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Sync(), target.Close())
}
