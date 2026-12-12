package service

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/usage"
)

// scope is the per-caller visibility filter: which projects they may read and
// whether they may read project-less ("loose") chat runs from other users.
type scope struct {
	isAdmin  bool
	email    string
	projects map[string]struct{}
}

// requireAdmin returns ErrAdminRequired unless the caller is an
// administrator. The price table and the rebuild are administrator-only.
func requireAdmin(c coreaccess.Caller) error {
	if !c.IsAdmin {
		return usage.ErrAdminRequired
	}
	return nil
}

// allowsProject reports whether the caller may filter by projectID.
func (s scope) allowsProject(projectID string) bool {
	if s.isAdmin {
		return true
	}
	if projectID == "" {
		return true
	}
	_, ok := s.projects[projectID]
	return ok
}

// allows reports whether the caller may see a record.
func (s scope) allows(record usage.Record) bool {
	if s.isAdmin {
		return true
	}
	if record.ProjectID == "" {
		// Loose chats have no membership list, so a member only sees the
		// runs attributed to their own account.
		return s.email != "" && record.UserEmail == s.email
	}
	_, ok := s.projects[record.ProjectID]
	return ok
}
