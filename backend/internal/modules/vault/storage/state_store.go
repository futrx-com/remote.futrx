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

// StateStore keeps vault.State in one file beside the projects' own.
type StateStore struct {
	path string
	mu   sync.Mutex
}

// NewStateStore returns the state in the vault folder of dataDir. Project
// files are named after hexadecimal IDs, so the name cannot collide.
func NewStateStore(dataDir string) *StateStore {
	return &StateStore{path: filepath.Join(dataDir, "vault", "state.json")}
}

// Load returns the state, which is empty at first.
func (s *StateStore) Load() (vault.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

// Update saves what change makes of the state.
func (s *StateStore) Update(change func(*vault.State)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.load()
	if err != nil {
		return err
	}
	change(&state)
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := corestorage.ReplaceFile(s.path, append(raw, '\n'), corestorage.FileMode); err != nil {
		return err
	}
	return corestorage.SyncDir(filepath.Dir(s.path))
}

// load reads the state while the lock is held.
func (s *StateStore) load() (vault.State, error) {
	var state vault.State
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("parse the vault's state: %w", err)
	}
	return state, nil
}
