package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"golang.org/x/sys/unix"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ReclaimResult is what reclaiming the dropped search index's space did, with
// the space it needed and had.
type ReclaimResult struct {
	Status         string `json:"status"`
	ReusableBytes  int64  `json:"reusableBytes"`
	RequiredBytes  int64  `json:"requiredBytes"`
	AvailableBytes int64  `json:"availableBytes"`
	ReclaimedBytes int64  `json:"reclaimedBytes,omitempty"`
}

// availableDiskBytes returns the space free to unprivileged users on root's
// file system.
func availableDiskBytes(root string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(root, &stat); err != nil {
		return 0, err
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

// The caller holds the offline store lease through replacement. A completed
// receipt travels with the database, including when it is backed up or restored.
func reclaimSearchSpace(ctx context.Context, root string, db *sql.DB, available func(string) (int64, error)) (*ReclaimResult, error) {
	var present, complete bool
	err := db.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM pragma_table_info('conversation_migration') WHERE name='search_space_reclaimed'),
 EXISTS(SELECT 1 FROM conversation_migration WHERE id=1 AND status='complete')`).Scan(&present, &complete)
	if err != nil || !complete {
		return nil, err
	}
	receipt := chat.MarkSearchReclaimedSQL
	if present {
		var done bool
		if err := db.QueryRowContext(ctx, "SELECT search_space_reclaimed FROM conversation_migration WHERE id=1").Scan(&done); err != nil || done {
			return nil, err
		}
	} else {
		// Leave the original untouched on deferral. Record completion in the
		// compact copy or, when there are no free pages, in the original.
		receipt = "ALTER TABLE conversation_migration ADD COLUMN search_space_reclaimed INTEGER NOT NULL DEFAULT 0;" + receipt
	}

	var pages, free, pageSize int64
	if err := db.QueryRowContext(ctx, "SELECT page_count,freelist_count,page_size FROM pragma_page_count,pragma_freelist_count,pragma_page_size").Scan(&pages, &free, &pageSize); err != nil {
		return nil, err
	}
	if free == 0 {
		_, err := db.ExecContext(ctx, receipt)
		return nil, err
	}
	live := (pages - free) * pageSize
	// Allow 10% beyond the occupied pages for differences in packing and
	// temporary work. SQLite may still report a full disk or a quota mid-copy.
	result := &ReclaimResult{ReusableBytes: free * pageSize, RequiredBytes: live + live/10}
	result.AvailableBytes, err = available(root)
	if err != nil {
		return nil, err
	}
	if result.AvailableBytes < result.RequiredBytes {
		result.Status = chat.ReclaimDeferred
		return result, nil
	}
	log.Printf("Reclaiming conversation storage: %d reusable bytes; copying and verifying the database", result.ReusableBytes)
	stage := filepath.Join(root, chat.DatabaseFile+".reclaiming")
	size, err := replaceWithCompactCopy(ctx, root, db, stage, receipt, pages*pageSize)
	cleanupErr := clearReclaimStage(stage)
	if cleanupErr != nil {
		return nil, errors.Join(err, cleanupErr)
	}
	if err != nil {
		var sqliteErr *sqlite.Error
		diskFull := errors.Is(err, unix.ENOSPC) || errors.Is(err, unix.EDQUOT) ||
			(errors.As(err, &sqliteErr) && sqliteErr.Code()&255 == sqlite3.SQLITE_FULL)
		if size == 0 && diskFull {
			result.Status = chat.ReclaimDeferred
			return result, nil
		}
		return nil, fmt.Errorf("reclaim conversation storage: %w", err)
	}
	result.Status = "complete"
	result.ReclaimedBytes = pages*pageSize - size
	return result, nil
}

// clearReclaimStage removes the reclaim copy at stage and its journal files.
func clearReclaimStage(stage string) error {
	for _, suffix := range []string{"-journal", "-wal", "-shm", ""} {
		if err := os.Remove(stage + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// replaceWithCompactCopy writes a verified compact copy of source to stage
// with the receipt and, when it is smaller, replaces the database with it and
// returns its size. Otherwise it commits the receipt to the original and
// returns originalBytes.
func replaceWithCompactCopy(ctx context.Context, root string, source *sql.DB, stage, receipt string, originalBytes int64) (int64, error) {
	// SQLite must incorporate committed WAL frames before swapping the main
	// file. Keep its exclusive lock while the verified snapshot is built.
	if _, err := source.ExecContext(ctx, "PRAGMA locking_mode=EXCLUSIVE; BEGIN EXCLUSIVE; COMMIT"); err != nil {
		return 0, err
	}
	var busy, frames, copied int
	if err := source.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &copied); err != nil {
		return 0, err
	}
	if busy != 0 {
		return 0, errors.New("conversation WAL checkpoint is busy")
	}
	f, err := os.OpenFile(stage, os.O_CREATE|os.O_EXCL|os.O_RDWR, corestorage.FileMode)
	if err != nil {
		return 0, err
	}
	var owner unix.Stat_t
	if err := unix.Stat(filepath.Join(root, chat.DatabaseFile), &owner); err != nil {
		return 0, errors.Join(err, f.Close())
	}
	var stageOwner unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &stageOwner); err != nil {
		return 0, errors.Join(err, f.Close())
	}
	if owner.Uid != stageOwner.Uid || owner.Gid != stageOwner.Gid {
		if err := f.Chown(int(owner.Uid), int(owner.Gid)); err != nil {
			return 0, errors.Join(err, f.Close())
		}
	}
	if err := f.Close(); err != nil {
		return 0, err
	}
	if err := writeVerifiedCopy(ctx, source, stage, receipt); err != nil {
		return 0, err
	}
	info, err := os.Stat(stage)
	if err != nil {
		return 0, err
	}
	if info.Size() >= originalBytes {
		_, err := source.ExecContext(ctx, receipt)
		if err != nil {
			return 0, err
		}
		return originalBytes, nil
	}
	if err = source.Close(); err != nil {
		return 0, err
	}
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	if err = os.Rename(stage, filepath.Join(root, chat.DatabaseFile)); err != nil {
		return 0, err
	}
	return info.Size(), syncPath(root)
}
