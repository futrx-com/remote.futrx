// Package storage keeps the user directory in one JSON file,
// DATA_DIR/users.json, mode 0600, replaced through a temporary file. Every
// email is normalized (lowercased, trimmed) before it is persisted.
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
)

// Store keeps the user directory in one JSON file. It implements
// service.Repository.
type Store struct {
	path string

	mu sync.Mutex
}

// usersFile is the shape of users.json.
type usersFile struct {
	Users []user.User `json:"users"`
}

// New returns a Store that keeps its file in dataDir, creating the folder if
// it is missing.
func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{path: filepath.Join(dataDir, user.StorageFile)}, nil
}

// List returns every user, sorted by email.
func (s *Store) List(_ context.Context) ([]user.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	out := make([]user.User, 0, len(m))
	for _, u := range m {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Email < out[j].Email })
	return out, nil
}

// Get returns the user stored under email, or nil when there is none.
func (s *Store) Get(_ context.Context, email string) (*user.User, error) {
	em := user.NormalizeEmail(email)
	if em == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	u, ok := m[em]
	if !ok {
		return nil, nil
	}
	return &u, nil
}

// Add stores u, or returns ErrAlreadyExists when its email is taken.
func (s *Store) Add(_ context.Context, u user.User) error {
	em := user.NormalizeEmail(u.Email)
	if em == "" {
		return user.ErrInvalidEmail
	}
	u.Email = em
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return err
	}
	if _, exists := m[em]; exists {
		return user.ErrAlreadyExists
	}
	m[em] = u
	return s.saveLocked(m)
}

// Remove deletes the user stored under email, or returns ErrNotFound.
func (s *Store) Remove(_ context.Context, email string) error {
	em := user.NormalizeEmail(email)
	if em == "" {
		return user.ErrInvalidEmail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return err
	}
	if _, ok := m[em]; !ok {
		return user.ErrNotFound
	}
	delete(m, em)
	return s.saveLocked(m)
}

// SetRole changes the role of the user stored under email, or returns
// ErrNotFound.
func (s *Store) SetRole(_ context.Context, email string, role user.Role) error {
	em := user.NormalizeEmail(email)
	if em == "" {
		return user.ErrInvalidEmail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return err
	}
	u, ok := m[em]
	if !ok {
		return user.ErrNotFound
	}
	u.Role = role
	m[em] = u
	return s.saveLocked(m)
}

// SetName changes the display name of the user stored under email, or returns
// ErrNotFound.
func (s *Store) SetName(_ context.Context, email, name string) error {
	em := user.NormalizeEmail(email)
	if em == "" {
		return user.ErrInvalidEmail
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return err
	}
	u, ok := m[em]
	if !ok {
		return user.ErrNotFound
	}
	u.Name = name
	m[em] = u
	return s.saveLocked(m)
}

// Count returns how many users are stored.
func (s *Store) Count(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadLocked()
	if err != nil {
		return 0, err
	}
	return len(m), nil
}

// loadLocked reads the file into a map keyed by normalized email. A missing
// or empty file is an empty directory. The caller holds s.mu.
func (s *Store) loadLocked() (map[string]user.User, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]user.User{}, nil
		}
		return nil, err
	}
	var f usersFile
	if len(raw) == 0 {
		return map[string]user.User{}, nil
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse users.json: %w", err)
	}
	m := make(map[string]user.User, len(f.Users))
	for _, u := range f.Users {
		em := user.NormalizeEmail(u.Email)
		if em == "" {
			continue
		}
		u.Email = em
		u.Role = user.NormalizeRole(string(u.Role))
		m[em] = u
	}
	return m, nil
}

// saveLocked writes m sorted by email, replacing the file through a temporary
// copy. The caller holds s.mu.
func (s *Store) saveLocked(m map[string]user.User) error {
	out := usersFile{Users: make([]user.User, 0, len(m))}
	for _, u := range m {
		out.Users = append(out.Users, u)
	}
	sort.Slice(out.Users, func(i, j int) bool {
		return out.Users[i].Email < out.Users[j].Email
	})

	return corestorage.ReplaceFileWith(s.path, corestorage.FileMode, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	})
}
