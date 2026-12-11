package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
)

// Store persists links in one private JSON file per project.
type Store struct {
	root string

	mu    sync.Mutex
	locks map[projectshare.ProjectID]*sync.Mutex
}

// New opens the share directory under the application data directory.
func New(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, "projectshares")
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create projectshares dir: %w", err)
	}
	_ = os.Chmod(dir, corestorage.DirMode)
	return &Store{root: dir, locks: map[projectshare.ProjectID]*sync.Mutex{}}, nil
}

// path returns the path of a project’s share file.
func (s *Store) path(id projectshare.ProjectID) string {
	return filepath.Join(s.root, string(id)+".json")
}

// lock returns the mutex shared by readers and writers for one project.
func (s *Store) lock(id projectshare.ProjectID) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.locks[id]; ok {
		return m
	}
	m := &sync.Mutex{}
	s.locks[id] = m
	return m
}

// List reads a snapshot of the project’s records.
func (s *Store) List(_ context.Context, projectID projectshare.ProjectID) ([]projectshare.Record, error) {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	return s.loadLocked(projectID)
}

// Update holds the project lock across reading, applying the change, and saving.
func (s *Store) Update(
	_ context.Context,
	projectID projectshare.ProjectID,
	fn func([]projectshare.Record) ([]projectshare.Record, error),
) ([]projectshare.Record, error) {
	if fn == nil {
		return nil, errors.New("share update function is required")
	}
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()

	current, err := s.loadLocked(projectID)
	if err != nil {
		return nil, err
	}
	next, err := fn(current)
	if err != nil {
		return nil, err
	}
	if err := s.saveLocked(projectID, next); err != nil {
		return nil, err
	}
	return next, nil
}

// loadLocked reads a share file while the caller holds its project lock.
func (s *Store) loadLocked(id projectshare.ProjectID) ([]projectshare.Record, error) {
	raw, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	var file sharesFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("parse shares for %s: %w", id, err)
	}
	return shareRecordsToService(file.Shares), nil
}

// saveLocked replaces the project file atomically or removes it when empty.
func (s *Store) saveLocked(id projectshare.ProjectID, shares []projectshare.Record) error {
	if len(shares) == 0 {
		if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	out := sharesFile{Shares: shareRecordsFromService(shares), UpdatedAt: time.Now().UnixMilli()}

	return corestorage.ReplaceFileWith(s.path(id), corestorage.FileMode, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	})
}
