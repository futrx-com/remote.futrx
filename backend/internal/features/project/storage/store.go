package storage

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// Store persists project metadata and maintains a slug index.
type Store struct {
	root          string
	workspaceRoot string
	mu            sync.Mutex
	locks         map[service.ID]*sync.Mutex
	indexMu       sync.RWMutex
	bySlug        map[string]service.ID
}

var _ service.Repository = (*Store)(nil)

// New opens project metadata with the default workspace root.
func New(dataDir string) (*Store, error) {
	return NewWithWorkspaceRoot(dataDir, project.WorkspaceRoot)
}

// NewWithWorkspaceRoot opens the metadata directory and rebuilds the slug index.
func NewWithWorkspaceRoot(dataDir, workspaceRoot string) (*Store, error) {
	dir := filepath.Join(dataDir, "projects")
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create projects dir: %w", err)
	}
	if err := os.MkdirAll(workspaceRoot, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace root: %w", err)
	}
	s := &Store{
		root:          dir,
		workspaceRoot: workspaceRoot,
		locks:         map[service.ID]*sync.Mutex{},
		bySlug:        map[string]service.ID{},
	}
	if err := s.loadSlugIndex(); err != nil {
		return nil, err
	}
	return s, nil
}

// projectDir returns the project's metadata directory.
func (s *Store) projectDir(id service.ID) string {
	return filepath.Join(s.root, string(id))
}

// WorkspaceDir returns the host workspace path for a project slug.
func (s *Store) WorkspaceDir(slug string) string {
	return filepath.Join(s.workspaceRoot, slug, "workspace")
}

// lock returns the mutex for one project's records.
func (s *Store) lock(id service.ID) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.locks[id]; ok {
		return m
	}
	m := &sync.Mutex{}
	s.locks[id] = m
	return m
}

// newProjectID generates a random hexadecimal project identifier.
func newProjectID() service.ID {
	var b [6]byte
	_, _ = crand.Read(b[:])
	return service.ID(hex.EncodeToString(b[:]))
}

// Create reserves a unique name and slug and creates the project workspace.
func (s *Store) Create(ctx context.Context, m service.Meta) (service.Meta, error) {
	if strings.TrimSpace(m.Name) == "" {
		return service.Meta{}, project.ErrNameRequired
	}
	base := m.Slug
	if base == "" {
		base = service.Slugify(m.Name)
	}
	if !service.ValidSlug(base) {
		base = service.Slugify(m.Name)
	}

	s.indexMu.Lock()
	defer s.indexMu.Unlock()

	taken, err := s.nameTakenLocked(m.Name, "")
	if err != nil {
		return service.Meta{}, err
	}
	if taken {
		return service.Meta{}, project.ErrNameAlreadyExists
	}

	slug, err := s.resolveSlugLocked(base)
	if err != nil {
		return service.Meta{}, err
	}
	now := time.Now().UnixMilli()
	m.ID = newProjectID()
	m.Slug = slug
	m.Cwd = s.WorkspaceDir(slug)
	m.ContainerName = slug
	if m.Status == "" {
		m.Status = project.StatusProvisioning
	}
	if m.CreatedAt == 0 {
		m.CreatedAt = now
	}
	m.UpdatedAt = now
	if m.Order == 0 {
		m.Order = now
	}

	if err := s.writeMeta(m); err != nil {
		return service.Meta{}, err
	}
	s.bySlug[slug] = m.ID
	return m, nil
}

// Get loads a project by ID.
func (s *Store) Get(ctx context.Context, id service.ID) (service.Meta, error) {
	return s.readMeta(id)
}

// GetBySlug resolves the indexed slug and reads its record.
func (s *Store) GetBySlug(ctx context.Context, slug string) (service.Meta, error) {
	s.indexMu.RLock()
	id, ok := s.bySlug[slug]
	s.indexMu.RUnlock()
	if !ok {
		return service.Meta{}, project.ErrNotFound
	}
	return s.Get(ctx, id)
}

// List loads project metadata in display order.
func (s *Store) List(ctx context.Context) ([]service.Meta, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	out := make([]service.Meta, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := s.readMeta(service.ID(e.Name()))
		if err != nil {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		left := projectOrder(out[i])
		right := projectOrder(out[j])
		if left == right {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return left > right
	})
	return out, nil
}

// projectOrder returns the stored display order or the legacy creation-time fallback.
func projectOrder(m service.Meta) int64 {
	if m.Order != 0 {
		return m.Order
	}
	return m.CreatedAt
}

// Update applies a metadata mutation under the project lock.
func (s *Store) Update(
	ctx context.Context,
	id service.ID,
	fn func(*service.Meta),
) (service.Meta, error) {
	lk := s.lock(id)
	lk.Lock()
	defer lk.Unlock()
	s.indexMu.Lock()
	defer s.indexMu.Unlock()

	m, err := s.readMeta(id)
	if err != nil {
		return service.Meta{}, err
	}
	previousName := m.Name
	fn(&m)
	if !sameProjectName(previousName, m.Name) {
		taken, err := s.nameTakenLocked(m.Name, id)
		if err != nil {
			return service.Meta{}, err
		}
		if taken {
			return service.Meta{}, project.ErrNameAlreadyExists
		}
	}
	m.UpdatedAt = time.Now().UnixMilli()
	if err := s.writeMeta(m); err != nil {
		return service.Meta{}, err
	}
	return m, nil
}

// SetStatus records the project's runtime state and error message.
func (s *Store) SetStatus(
	ctx context.Context,
	id service.ID,
	status service.Status,
	errMsg string,
) (service.Meta, error) {
	return s.Update(ctx, id, func(m *service.Meta) {
		m.Status = status
		m.ErrorMsg = errMsg
	})
}

// Delete removes the project and releases its slug.
func (s *Store) Delete(ctx context.Context, id service.ID) error {
	lk := s.lock(id)
	lk.Lock()
	defer lk.Unlock()

	m, err := s.readMeta(id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(s.projectDir(id)); err != nil {
		return fmt.Errorf("remove project meta dir: %w", err)
	}
	if m.Cwd != "" {
		_ = os.RemoveAll(filepath.Dir(m.Cwd))
	}
	s.indexMu.Lock()
	delete(s.bySlug, m.Slug)
	s.indexMu.Unlock()
	s.mu.Lock()
	delete(s.locks, id)
	s.mu.Unlock()
	return nil
}

// readMeta decodes metadata for a validated project ID.
func (s *Store) readMeta(id service.ID) (service.Meta, error) {
	if !service.ValidID(id) {
		return service.Meta{}, project.ErrInvalidID
	}
	data, err := os.ReadFile(filepath.Join(s.projectDir(id), "meta.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return service.Meta{}, project.ErrNotFound
		}
		return service.Meta{}, err
	}
	var m service.Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return service.Meta{}, fmt.Errorf("parse meta for %s: %w", id, err)
	}
	return m, nil
}

// writeMeta atomically replaces the persisted metadata.
func (s *Store) writeMeta(m service.Meta) error {
	dir := s.projectDir(m.ID)
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return corestorage.ReplaceFile(filepath.Join(dir, "meta.json"), data, corestorage.FileMode)
}

// loadSlugIndex rebuilds slug lookups from persisted metadata.
func (s *Store) loadSlugIndex() error {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m, err := s.readMeta(service.ID(e.Name()))
		if err != nil {
			continue
		}
		s.bySlug[m.Slug] = m.ID
	}
	return nil
}

// resolveSlugLocked selects a free slug under the index lock.
func (s *Store) resolveSlugLocked(base string) (string, error) {
	if _, taken := s.bySlug[base]; !taken {
		return base, nil
	}
	for i := 2; i < 1000; i++ {
		suffix := fmt.Sprintf("-%d", i)
		stem := base
		if len(stem)+len(suffix) > project.MaxSlugLen {
			stem = stem[:project.MaxSlugLen-len(suffix)]
		}
		cand := strings.TrimRight(stem, "-") + suffix
		if _, taken := s.bySlug[cand]; !taken {
			return cand, nil
		}
	}
	return "", errors.New("could not find an available slug")
}

// nameTakenLocked checks for another project with the same normalized name.
func (s *Store) nameTakenLocked(name string, except service.ID) (bool, error) {
	for _, id := range s.bySlug {
		if id == except {
			continue
		}
		m, err := s.readMeta(id)
		if err != nil {
			// Delete removes project metadata before releasing its slug from the
			// index. Treat that short-lived stale entry as already deleted.
			if errors.Is(err, project.ErrNotFound) {
				continue
			}
			return false, err
		}
		if sameProjectName(m.Name, name) {
			return true, nil
		}
	}
	return false, nil
}

// sameProjectName compares names after trimming whitespace and ignoring case.
func sameProjectName(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
}
