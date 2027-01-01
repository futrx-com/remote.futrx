package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// StateStore keeps vault.State in one file beside the projects' own. Another
// process of the server may change it too, during an update.
type StateStore struct {
	path string
}

// NewStateStore returns the state in the vault folder of dataDir. Project
// files are named after hexadecimal IDs, so the name cannot collide.
func NewStateStore(dataDir string) *StateStore {
	return &StateStore{path: filepath.Join(dataDir, "vault", "state.json")}
}

// Load returns the state, which is empty at first.
func (s *StateStore) Load() (vault.State, error) {
	var state vault.State
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("%s is damaged; restore it from a backup: %w", s.path, err)
	}
	return state, nil
}

// Update saves what change makes of the state.
func (s *StateStore) Update(change func(*vault.State)) error {
	unlock, err := corestorage.LockFile(context.Background(), s.path+".lock")
	if err != nil {
		return err
	}
	defer unlock()
	state, err := s.Load()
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
