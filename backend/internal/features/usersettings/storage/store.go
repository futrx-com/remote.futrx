package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
)

var _ service.Repository = (*Store)(nil)

// Store keeps each user's settings in its own JSON file. It implements
// service.Repository.
type Store struct {
	root string
	mu   sync.Mutex
}

// New returns a Store that keeps its files in dataDir/user-settings, creating
// the folder if it is missing.
func New(dataDir string) (*Store, error) {
	dir := filepath.Join(dataDir, usersettings.StorageDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create user settings dir: %w", err)
	}
	return &Store{root: dir}, nil
}

// Get reads the user's settings, or returns ErrNotFound when they have never
// saved any.
func (s *Store) Get(ctx context.Context, key service.Key) (service.Settings, error) {
	select {
	case <-ctx.Done():
		return service.Settings{}, ctx.Err()
	default:
	}

	path, err := s.path(key)
	if err != nil {
		return service.Settings{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return service.Settings{}, usersettings.ErrNotFound
		}
		return service.Settings{}, fmt.Errorf("read user settings: %w", err)
	}

	var settings service.Settings
	if err := json.Unmarshal(data, &settings); err != nil {
		return service.Settings{}, fmt.Errorf("parse user settings: %w", err)
	}
	return settings, nil
}

// Save writes the user's settings and returns them. It writes a temporary file
// and renames it over the old one, so a crash never leaves a half-written file.
func (s *Store) Save(
	ctx context.Context,
	key service.Key,
	settings service.Settings,
) (service.Settings, error) {
	select {
	case <-ctx.Done():
		return service.Settings{}, ctx.Err()
	default:
	}

	path, err := s.path(key)
	if err != nil {
		return service.Settings{}, err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return service.Settings{}, fmt.Errorf("marshal user settings: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.root, 0o700); err != nil {
		return service.Settings{}, fmt.Errorf("create user settings dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.root, "settings-*.tmp")
	if err != nil {
		return service.Settings{}, fmt.Errorf("create temp user settings: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return service.Settings{}, fmt.Errorf("write temp user settings: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return service.Settings{}, fmt.Errorf("close temp user settings: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return service.Settings{}, fmt.Errorf("replace user settings: %w", err)
	}
	return settings, nil
}

// path returns the file for key, named after the key's SHA-256 so the key
// itself never appears on disk, or ErrInvalidIdentity when the key is empty.
func (s *Store) path(key service.Key) (string, error) {
	value := strings.TrimSpace(string(key))
	if value == "" {
		return "", usersettings.ErrInvalidIdentity
	}
	sum := sha256.Sum256([]byte(value))
	return filepath.Join(s.root, "sha256-"+hex.EncodeToString(sum[:])+".json"), nil
}
