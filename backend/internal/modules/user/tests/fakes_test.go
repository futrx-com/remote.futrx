package tests

import (
	"context"
	"sort"
	"strings"
	"sync"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
)

// memoryRepository is an in-memory service.Repository keyed by normalized
// email. It counts removals so a test can tell whether one happened.
type memoryRepository struct {
	mu      sync.Mutex
	users   map[string]user.User
	removed []string
}

// signIn is a fixed answer to the sign-in questions the directory asks.
type signIn struct {
	localAdmin    string
	googleEnabled bool
}

// auditLog records every audit entry.
type auditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// removalCleanup records whose resources were revoked and fails with err.
type removalCleanup struct {
	emails []string
	err    error
}

// newMemoryRepository returns a repository holding users.
func newMemoryRepository(users ...user.User) *memoryRepository {
	r := &memoryRepository{users: map[string]user.User{}}
	for _, u := range users {
		r.users[user.NormalizeEmail(u.Email)] = u
	}
	return r
}

// List returns every user, sorted by email.
func (r *memoryRepository) List(context.Context) ([]user.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]user.User, 0, len(r.users))
	for _, u := range r.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Email < out[j].Email })
	return out, nil
}

// Get returns the user stored under email, or nil.
func (r *memoryRepository) Get(_ context.Context, email string) (*user.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[user.NormalizeEmail(email)]
	if !ok {
		return nil, nil
	}
	return &u, nil
}

// Add stores u.
func (r *memoryRepository) Add(_ context.Context, u user.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[u.Email]; ok {
		return user.ErrAlreadyExists
	}
	r.users[u.Email] = u
	return nil
}

// Remove deletes the user stored under email.
func (r *memoryRepository) Remove(_ context.Context, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.removed = append(r.removed, email)
	delete(r.users, email)
	return nil
}

// SetRole changes the role of the user stored under email.
func (r *memoryRepository) SetRole(_ context.Context, email string, role user.Role) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := r.users[email]
	u.Role = role
	r.users[email] = u
	return nil
}

// SetName changes the display name of the user stored under email.
func (r *memoryRepository) SetName(_ context.Context, email, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	email = user.NormalizeEmail(email)
	u, ok := r.users[email]
	if !ok {
		return user.ErrNotFound
	}
	u.Name = name
	r.users[email] = u
	return nil
}

// Count returns how many users are stored.
func (r *memoryRepository) Count(context.Context) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.users), nil
}

// IsLocalAdmin reports whether email is the configured local administrator.
func (s signIn) IsLocalAdmin(email string) bool {
	return s.localAdmin != "" && strings.EqualFold(strings.TrimSpace(email), s.localAdmin)
}

// GoogleOAuthEnabled reports whether Google sign-in is configured.
func (s signIn) GoogleOAuthEnabled() bool {
	return s.googleEnabled
}

// Record keeps entry.
func (l *auditLog) Record(_ context.Context, entry coreaudit.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

// actions returns the action of every recorded entry, in order.
func (l *auditLog) actions() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	actions := make([]string, 0, len(l.entries))
	for _, entry := range l.entries {
		actions = append(actions, entry.Action)
	}
	return actions
}

// CleanupRemovedUser records email and returns c.err.
func (c *removalCleanup) CleanupRemovedUser(_ context.Context, email string) error {
	c.emails = append(c.emails, email)
	return c.err
}

// failingRepository is a service.Repository whose every call fails with err.
type failingRepository struct {
	err error
}

// List fails.
func (r failingRepository) List(context.Context) ([]user.User, error) { return nil, r.err }

// Get fails.
func (r failingRepository) Get(context.Context, string) (*user.User, error) { return nil, r.err }

// Add fails.
func (r failingRepository) Add(context.Context, user.User) error { return r.err }

// Remove fails.
func (r failingRepository) Remove(context.Context, string) error { return r.err }

// SetRole fails.
func (r failingRepository) SetRole(context.Context, string, user.Role) error { return r.err }

// SetName fails.
func (r failingRepository) SetName(context.Context, string, string) error { return r.err }

// Count fails.
func (r failingRepository) Count(context.Context) (int, error) { return 0, r.err }

// listFailingRepository is a memoryRepository whose List fails with err.
type listFailingRepository struct {
	*memoryRepository
	err error
}

// List fails.
func (r *listFailingRepository) List(context.Context) ([]user.User, error) { return nil, r.err }
