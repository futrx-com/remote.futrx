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
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// entry is a stored secret value and the time it was last set.
type entry struct {
	Value     string `json:"value"`
	UpdatedAt int64  `json:"updatedAt"`
}

// SecretStore persists project environment variables and their update times.
type SecretStore struct {
	root string

	mu    sync.Mutex
	locks map[project.ID]*sync.Mutex
}

// NewSecretStore opens the directory of private project secret files.
func NewSecretStore(dataDir string) (*SecretStore, error) {
	dir := filepath.Join(dataDir, "projectsecrets")
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create projectsecrets dir: %w", err)
	}
	// Ensure dir mode (MkdirAll respects umask).
	_ = os.Chmod(dir, corestorage.DirMode)
	return &SecretStore{root: dir, locks: map[project.ID]*sync.Mutex{}}, nil
}

// path returns the data file for the given project.
func (s *SecretStore) path(id project.ID) string {
	return filepath.Join(s.root, string(id)+".json")
}

// lock returns the mutex for one project's records.
func (s *SecretStore) lock(id project.ID) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.locks[id]; ok {
		return m
	}
	m := &sync.Mutex{}
	s.locks[id] = m
	return m
}

// LockChanges keeps every other holder, in this process or another one of the
// server, from changing the project's variables until the returned function is
// called. The methods here do not take it themselves.
func (s *SecretStore) LockChanges(ctx context.Context, projectID project.ID) (func(), error) {
	return corestorage.LockFile(ctx, s.lockPath(projectID))
}

// lockPath returns the file LockChanges locks for the given project.
func (s *SecretStore) lockPath(id project.ID) string {
	return filepath.Join(s.root, string(id)+".lock")
}

// loadLocked reads a project's records while its lock is held.
func (s *SecretStore) loadLocked(id project.ID) (map[string]entry, error) {
	raw, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]entry{}, nil
		}
		return nil, err
	}
	out := map[string]entry{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("unmarshal secrets for %s: %w", id, err)
	}
	return out, nil
}

// saveLocked persists the project's entries while its lock is held.
func (s *SecretStore) saveLocked(id project.ID, m map[string]entry) error {
	return corestorage.ReplaceFileWith(s.path(id), corestorage.FileMode, func(w io.Writer) error {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(m)
	})
}

// List returns stored variables in key order.
func (s *SecretStore) List(_ context.Context, projectID project.ID) ([]project.Secret, error) {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()

	m, err := s.loadLocked(projectID)
	if err != nil {
		return nil, err
	}
	out := make([]project.Secret, 0, len(m))
	for k, v := range m {
		out = append(out, project.Secret{Key: k, Value: v.Value, UpdatedAt: v.UpdatedAt})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// Set writes a value and its update timestamp.
func (s *SecretStore) Set(_ context.Context, projectID project.ID, key, value string) (project.Secret, error) {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()

	m, err := s.loadLocked(projectID)
	if err != nil {
		return project.Secret{}, err
	}
	now := time.Now().Unix()
	m[key] = entry{Value: value, UpdatedAt: now}
	if err := s.saveLocked(projectID, m); err != nil {
		return project.Secret{}, err
	}
	return project.Secret{Key: key, Value: value, UpdatedAt: now}, nil
}

// Delete removes one environment variable from persistent storage.
func (s *SecretStore) Delete(_ context.Context, projectID project.ID, key string) error {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()

	m, err := s.loadLocked(projectID)
	if err != nil {
		return err
	}
	if _, ok := m[key]; !ok {
		return nil
	}
	delete(m, key)
	if len(m) == 0 {
		// Optional: remove the file entirely when empty. Keeps the
		// projectsecrets dir tidy.
		if err := os.Remove(s.path(projectID)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return s.saveLocked(projectID, m)
}

// DeleteAll removes the project's persisted entries.
func (s *SecretStore) DeleteAll(_ context.Context, projectID project.ID) error {
	mu := s.lock(projectID)
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{s.path(projectID), s.lockPath(projectID)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// WriteWorkspaceEnv mirrors the current secrets into the container workspace.
func (s *SecretStore) WriteWorkspaceEnv(cwd string, secrets []project.Secret) error {
	path := filepath.Join(cwd, project.EnvFileName)
	if len(secrets) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove .env: %w", err)
		}
		return nil
	}

	var buf strings.Builder
	buf.WriteString(project.EnvHeader)
	for _, sec := range secrets {
		buf.WriteString(sec.Key)
		buf.WriteByte('=')
		buf.WriteString(escapeEnvValue(sec.Value))
		buf.WriteByte('\n')
	}

	// Atomic write: temp file in the same dir, then rename.
	tmp, err := os.CreateTemp(cwd, ".env-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp .env: %w", err)
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp .env: %w", err)
	}
	if _, err := tmp.WriteString(buf.String()); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp .env: %w", err)
	}
	// Chown to the container's mapped root uid BEFORE rename so the container
	// sees correct ownership the instant the file appears. It goes through the
	// open file, because the container can put a link at the name meanwhile.
	if err := tmp.Chown(project.ContainerRootHostUID, project.ContainerRootHostUID); err != nil {
		tmp.Close()
		return fmt.Errorf("chown temp .env: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp .env: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename .env: %w", err)
	}
	return nil
}

// escapeEnvValue produces a double-quoted .env value with conservative
// escaping: backslash and double-quote get backslash-escaped; \n and \r
// become literal \n / \r escape sequences (most dotenv libs decode them).
func escapeEnvValue(v string) string {
	var b strings.Builder
	b.Grow(len(v) + 2)
	b.WriteByte('"')
	for _, r := range v {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
