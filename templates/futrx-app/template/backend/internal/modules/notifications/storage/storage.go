// Package storage keeps the push keys and device addresses in a file only the app can read.
package storage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"

	"app/internal/modules/notifications/types"
)

// File is where they are kept.
type File struct{ Path string }

// Load returns nothing if the file does not exist yet.
func (f File) Load() (*types.Saved, error) {
	text, err := os.ReadFile(f.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	saved := &types.Saved{}
	return saved, json.Unmarshal(text, saved)
}

// Save replaces the file in one step, so it is never half written.
func (f File) Save(saved types.Saved) error {
	text, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	if err := os.WriteFile(f.Path+".new", text, 0o600); err != nil {
		return err
	}
	return os.Rename(f.Path+".new", f.Path)
}
