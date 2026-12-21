package storage

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// BlockedStore keeps the last verified marketplace block list, so a restart
// without a reachable marketplace still enforces it.
type BlockedStore struct {
	path string
}

// NewBlockedStore keeps the list in <dataDir>/applications/blocked.json.
func NewBlockedStore(dataDir string) *BlockedStore {
	return &BlockedStore{path: filepath.Join(dataDir, applications.StoreDir, applications.StoreBlockedFile)}
}

// Load returns the saved list, which is empty before the first save.
func (s *BlockedStore) Load() ([]applications.BlockedRelease, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var releases []applications.BlockedRelease
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, err
	}
	return releases, nil
}

// Save replaces the saved list.
func (s *BlockedStore) Save(releases []applications.BlockedRelease) error {
	data, err := json.Marshal(releases)
	if err != nil {
		return err
	}
	return corestorage.ReplaceFile(s.path, data, corestorage.FileMode)
}
