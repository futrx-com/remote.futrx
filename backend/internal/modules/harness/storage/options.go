package storage

import (
	"errors"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// OptionStore replaces a harness's global values atomically, independently of other harnesses.
type OptionStore struct{ DataDir string }

// path only accepts harness IDs as file names.
func (s OptionStore) path(id harness.ProviderID) (string, error) {
	if !harness.ValidProviderID(id) {
		return "", os.ErrInvalid
	}
	return filepath.Join(s.DataDir, harness.OptionsDirectory, string(id)+".json"), nil
}

// Load reads a harness document or returns empty overrides for a new harness.
func (s OptionStore) Load(id harness.ProviderID) ([]byte, error) {
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []byte("{}"), nil
	}
	return data, err
}

// Save atomically replaces one document.
func (s OptionStore) Save(id harness.ProviderID, data []byte) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFile(path, data, corestorage.FileMode)
}
