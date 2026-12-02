package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type migrationStatus interface {
	MigrationComplete(context.Context) (bool, error)
}

// SQLite records cutover in the store. The legacy JSONL store has no marker.
func WithChatStore(store chat.Repository) Option {
	return func(s *Service) { s.migration, _ = store.(migrationStatus) }
}

var ErrMigrationSpace = errors.New("Not enough disk space for chat migration")

func (s *Service) checkMigrationSpace(ctx context.Context) error {
	if s.migration != nil {
		complete, err := s.migration.MigrationComplete(ctx)
		if err != nil {
			return fmt.Errorf("could not verify chat migration status: %w", err)
		}
		if complete {
			return nil
		}
	}

	chats := filepath.Join(s.dataDir, "chats")
	entries, err := os.ReadDir(chats)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("could not measure legacy chat logs: %w", err)
	}
	var logBytes uint64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(chats, entry.Name(), "events.jsonl")
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue // A new chat can have metadata but no events.
		}
		if err != nil {
			return fmt.Errorf("could not measure legacy chat logs: %w", err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("expected a regular chat log at %s", path)
		}
		logBytes += uint64(info.Size())
	}
	var fs syscall.Statfs_t
	if err := syscall.Statfs(s.dataDir, &fs); err != nil {
		return fmt.Errorf("could not check free disk space: %w", err)
	}
	return migrationSpaceError(logBytes, uint64(fs.Bavail)*uint64(fs.Bsize))
}

func migrationSpaceError(logBytes, available uint64) error {
	if logBytes <= available/3 {
		return nil
	}
	// Round the shortfall up so freeing the displayed amount is sufficient.
	const mib = 1 << 20
	shortfallMiB := 1 + (3*logBytes-available-1)/mib
	amount := fmt.Sprintf("%d MiB", shortfallMiB)
	if shortfallMiB >= 1024 {
		amount = fmt.Sprintf("%d GiB", 1+(shortfallMiB-1)/1024)
	}
	return fmt.Errorf("%w. Free another %s on the server data volume, then check for updates again. Migration needs three times the size of your legacy chat logs.", ErrMigrationSpace, amount)
}
