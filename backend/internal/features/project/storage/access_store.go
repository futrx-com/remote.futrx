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
	"strings"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// accessFile is the stored JSON representation of project membership.
type accessFile struct {
	Members   []string `json:"members"`
	UpdatedAt int64    `json:"updatedAt"`
}

// AccessStore persists membership lists in private per-project JSON files.
type AccessStore struct {
	root string

	mu    sync.Mutex
	locks map[service.ID]*sync.Mutex
}

var _ service.AccessRepository = (*AccessStore)(nil)

// NewAccessStore opens the directory of project membership files.
func NewAccessStore(dataDir string) (*AccessStore, error) {
	dir := filepath.Join(dataDir, "projectaccess")
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create projectaccess dir: %w", err)
	}
	_ = os.Chmod(dir, corestorage.DirMode)
	return &AccessStore{root: dir, locks: map[service.ID]*sync.Mutex{}}, nil
}

// path returns the data file for the given project.
func (s *AccessStore) path(id service.ID) string {
	return filepath.Join(s.root, string(id)+".json")
}

// lock returns the mutex for one project's records.
func (s *AccessStore) lock(id service.ID) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.locks[id]; ok {
		return m
	}
	m := &sync.Mutex{}
	s.locks[id] = m
	return m
}

// normalize trims and lowercases a membership key.
func normalize(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// loadLocked reads a project's records while its lock is held.
func (s *AccessStore) loadLocked(id service.ID) (map[string]struct{}, error) {
	raw, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]struct{}{}, nil
		}
		return nil, err
	}
	if len(raw) == 0 {
		return map[string]struct{}{}, nil
	}
	var f accessFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse access for %s: %w", id, err)
	}
	out := make(map[string]struct{}, len(f.Members))
	for _, m := range f.Members {
		em := normalize(m)
		if em == "" {
			continue
		}
		out[em] = struct{}{}
	}
	return out, nil
}

// saveLocked persists the project's entries while its lock is held.
func (s *AccessStore) saveLocked(id service.ID, members map[string]struct{}) error {
	if len(members) == 0 {
		if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	out := accessFile{
		Members:   make([]string, 0, len(members)),
		UpdatedAt: time.Now().UnixMilli(),
	}
	for em := range members {
		out.Members = append(out.Members, em)
	}
	sort.Strings(out.Members)

	return corestorage.ReplaceFileWith(s.path(id), corestorage.FileMode, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	})
}

// List returns the project's members in sorted order.
func (s *AccessStore) List(_ context.Context, projectID service.ID) ([]string, error) {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	m, err := s.loadLocked(projectID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(m))
	for em := range m {
		out = append(out, em)
	}
	sort.Strings(out)
	return out, nil
}

// Add stores a normalized member unless already present.
func (s *AccessStore) Add(_ context.Context, projectID service.ID, email string) error {
	em := normalize(email)
	if em == "" {
		return errors.New("empty email")
	}
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	m, err := s.loadLocked(projectID)
	if err != nil {
		return err
	}
	if _, exists := m[em]; exists {
		return nil
	}
	m[em] = struct{}{}
	return s.saveLocked(projectID, m)
}

// Remove removes the specified member and deletes an empty membership file.
func (s *AccessStore) Remove(_ context.Context, projectID service.ID, email string) error {
	em := normalize(email)
	if em == "" {
		return nil
	}
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	m, err := s.loadLocked(projectID)
	if err != nil {
		return err
	}
	if _, ok := m[em]; !ok {
		return nil
	}
	delete(m, em)
	return s.saveLocked(projectID, m)
}

// Set replaces the membership list with normalized, unique emails.
func (s *AccessStore) Set(_ context.Context, projectID service.ID, emails []string) error {
	m := make(map[string]struct{}, len(emails))
	for _, e := range emails {
		em := normalize(e)
		if em != "" {
			m[em] = struct{}{}
		}
	}
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	return s.saveLocked(projectID, m)
}

// Has checks for a normalized email in the project's stored membership.
func (s *AccessStore) Has(_ context.Context, projectID service.ID, email string) (bool, error) {
	em := normalize(email)
	if em == "" {
		return false, nil
	}
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	m, err := s.loadLocked(projectID)
	if err != nil {
		return false, err
	}
	_, ok := m[em]
	return ok, nil
}

// DeleteAll removes the project's persisted entries.
func (s *AccessStore) DeleteAll(_ context.Context, projectID service.ID) error {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	if err := os.Remove(s.path(projectID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
