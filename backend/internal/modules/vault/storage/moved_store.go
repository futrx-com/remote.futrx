package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// MovedStore keeps the record of the one-time move in one file beside the
// projects' own. It holds names, never values.
type MovedStore struct {
	path string
	mu   sync.Mutex
}

// NewMovedStore returns the record in the vault folder of dataDir. Project
// files are named after hexadecimal IDs, so the name cannot collide.
func NewMovedStore(dataDir string) *MovedStore {
	return &MovedStore{path: filepath.Join(dataDir, "vault", "moved-secrets.json")}
}

// Load returns the record, which is empty before the move.
func (s *MovedStore) Load() (vault.MovedSecrets, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Update saves what change makes of the record.
func (s *MovedStore) Update(change func(*vault.MovedSecrets)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	moved, err := s.load()
	if err != nil {
		return err
	}
	change(&moved)
	raw, err := json.MarshalIndent(moved, "", "  ")
	if err != nil {
		return err
	}
	return corestorage.ReplaceFile(s.path, append(raw, '\n'), corestorage.FileMode)
}

// load reads the record while the lock is held.
func (s *MovedStore) load() (vault.MovedSecrets, error) {
	var moved vault.MovedSecrets
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return moved, nil
	}
	if err != nil {
		return moved, err
	}
	if err := json.Unmarshal(raw, &moved); err != nil {
		return moved, fmt.Errorf("parse the record of moved secrets: %w", err)
	}
	return moved, nil
}
