package chatmigration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

// Keep the original event stat alongside the fingerprint so a retry can still
// verify meta.json if the process stopped just after unlinking events.jsonl.
type cleanupEntry struct {
	ID          servicechat.ID
	Fingerprint string
	EventStamp  string
}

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
		return errors.New("chat source directory changed; keeping source files")
	}
	chats, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer chats.Close()

	var manifest string
	if err := store.DB().QueryRowContext(ctx, "SELECT source_manifest FROM conversation_migration WHERE id=1 AND status='complete'").Scan(&manifest); err != nil {
		return err
	}
	if manifest == "fresh" {
		return nil
	}
	journal := filepath.Join(root, ".chat-source-cleanup.json")
	entries, err := cleanupEntries(root, journal, manifest)
	if err != nil || len(entries) == 0 {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := entry.remove(chats); err != nil {
			return fmt.Errorf("cleaning chat %s: %w", entry.ID, err)
		}
	}
	if err := os.Remove(journal); err != nil {
		return err
	}
	return ignoreNonemptyDir(syscall.Rmdir(path))
}

func cleanupEntries(root, journal, manifest string) ([]cleanupEntry, error) {
	var entries []cleanupEntry
	info, err := os.Lstat(journal)
	if errors.Is(err, os.ErrNotExist) {
		// A chat directory may still contain files the importer never owned.
		metadata, err := fs.Glob(os.DirFS(root), "chats/*/meta.json")
		if err != nil || len(metadata) == 0 {
			return nil, err
		}
		sources, current, err := discover(root)
		if err != nil || len(sources) == 0 {
			return nil, err
		}
		if current != manifest {
			return nil, errors.New("chat sources differ from the completed import; keeping source files")
		}
		for _, src := range sources {
			entries = append(entries, cleanupEntry{src.id, src.fingerprint, src.eventStamp})
		}
		f, err := os.CreateTemp(root, ".chat-source-cleanup-*.tmp")
		if err != nil {
			return nil, err
		}
		defer os.Remove(f.Name())
		err = json.NewEncoder(f).Encode(entries)
		if err == nil {
			err = f.Sync()
		}
		if err := errors.Join(err, f.Close()); err != nil {
			return nil, err
		}
		if err := os.Rename(f.Name(), journal); err != nil {
			return nil, err
		}
		parent, err := os.Open(root)
		if err != nil {
			return nil, err
		}
		defer parent.Close()
		return entries, parent.Sync()
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("unexpected file type for chat cleanup record")
	}
	data, err := os.ReadFile(journal)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	h := sha256.New()
	for _, e := range entries {
		if !servicechat.ValidID(e.ID) {
			return nil, errors.New("invalid chat ID in cleanup record")
		}
		fmt.Fprintf(h, "%s:%s\n", e.ID, e.Fingerprint)
	}
	if hex.EncodeToString(h.Sum(nil)) != manifest {
		return nil, errors.New("cleanup record differs from the completed import")
	}
	return entries, nil
}

func (e cleanupEntry) remove(chats *os.Root) error {
	id := string(e.ID)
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
	meta, err := dir.Lstat("meta.json")
	if errors.Is(err, os.ErrNotExist) {
		if _, err := dir.Lstat("events.jsonl"); !errors.Is(err, os.ErrNotExist) {
			return errors.New("cannot verify events without source metadata")
		}
		return ignoreNonemptyDir(chats.Remove(id))
	}
	if err != nil {
		return err
	}
	if !meta.Mode().IsRegular() || meta.Size() > 4*1024*1024 {
		return errors.New("source metadata changed")
	}
	raw, err := dir.ReadFile("meta.json")
	if err != nil {
		return err
	}
	if sourceFingerprint(raw, e.EventStamp) != e.Fingerprint {
		return errors.New("source metadata changed")
	}
	events, err := dir.Lstat("events.jsonl")
	if err == nil {
		if !events.Mode().IsRegular() || eventStamp(events) != e.EventStamp {
			return errors.New("source events changed")
		}
		if err := dir.Remove("events.jsonl"); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := dir.Remove("meta.json"); err != nil {
		return err
	}
	return ignoreNonemptyDir(chats.Remove(id))
}

// Unrelated files in a chat directory stay where they are.
func ignoreNonemptyDir(err error) error {
	if errors.Is(err, syscall.ENOTEMPTY) || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
