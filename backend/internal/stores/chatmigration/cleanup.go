package chatmigration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

// The store lease covers planning and unlinking. SQLite commits the verified
// file identities together so a later update can finish an interrupted cleanup.
func cleanupSources(ctx context.Context, root string, store *sqlitechat.Store) error {
	path := filepath.Join(root, "chats")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("chat source directory changed")
	}
	chats, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer chats.Close()

	db := store.DB()
	var manifest string
	var pending bool
	const cleanupState = `SELECT source_manifest, EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='chat_source_cleanup')
		FROM conversation_migration WHERE id=1 AND status='complete'`
	if err := db.QueryRowContext(ctx, cleanupState).Scan(&manifest, &pending); err != nil || manifest == "fresh" {
		return err
	}
	if !pending {
		metadata, err := fs.Glob(chats.FS(), "*/meta.json")
		if err != nil || len(metadata) == 0 {
			return err
		}
		if err := prepareCleanup(ctx, db, root, manifest); err != nil {
			return err
		}
	}
	rows, err := db.QueryContext(ctx, "SELECT chat_id, metadata, events FROM chat_source_cleanup ORDER BY chat_id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, meta, events string
		if err := rows.Scan(&id, &meta, &events); err != nil {
			return err
		}
		if err := removeChatFiles(chats, id, meta, events); err != nil {
			return fmt.Errorf("cleaning chat %s: %w", id, err)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, "DROP TABLE chat_source_cleanup"); err != nil {
		return err
	}
	return ignoreNonemptyDir(syscall.Rmdir(path))
}

func prepareCleanup(ctx context.Context, db *sql.DB, root, manifest string) error {
	sources, current, err := discover(root)
	if err != nil {
		return err
	}
	if current != manifest {
		return errors.New("chat sources differ from the completed import")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE chat_source_cleanup (chat_id TEXT PRIMARY KEY, metadata TEXT NOT NULL, events TEXT NOT NULL)"); err != nil {
		return err
	}
	for _, src := range sources {
		if _, err := tx.ExecContext(ctx, "INSERT INTO chat_source_cleanup VALUES (?,?,?)", src.id, fileIdentity(src.metaInfo), fileIdentity(src.eventsInfo)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func fileIdentity(info os.FileInfo) string {
	if info == nil {
		return ""
	}
	st := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d:%d:%d:%d:%d", st.Dev, st.Ino, st.Ctim.Sec, st.Ctim.Nsec, info.Size(), info.ModTime().UnixNano())
}

func removeChatFiles(chats *os.Root, id, meta, events string) error {
	info, err := chats.Lstat(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("source directory changed")
	}
	dir, err := chats.OpenRoot(id)
	if err != nil {
		return err
	}
	defer dir.Close()
	var files []string
	for name, want := range map[string]string{"meta.json": meta, "events.jsonl": events} {
		info, err := dir.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || fileIdentity(info) != want {
			return fmt.Errorf("%s changed", name)
		}
		files = append(files, name)
	}
	for _, name := range files {
		if err := dir.Remove(name); err != nil {
			return err
		}
	}
	return ignoreNonemptyDir(chats.Remove(id))
}

func ignoreNonemptyDir(err error) error {
	if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
