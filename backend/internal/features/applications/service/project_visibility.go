package service

import (
	"context"
	"fmt"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// projectVisibility tells which projects a caller can see, which scopes the
// web, socket, and UI extension routes. It needs both the account directory
// and the project directory; without them those routes are unavailable or
// global only.
type projectVisibility struct {
	accounts Accounts
	projects ProjectDirectory
}

// WebProject is a project a caller can see, by id and by the slug its web
// origins are named after.
type WebProject struct {
	ID   string
	Slug string
}

// available reports whether both directories were supplied.
func (v *projectVisibility) available() bool {
	return v.accounts != nil && v.projects != nil
}

// webProjects returns the projects whose web applications caller may open: a
// caller who is not a registered user gets applications.ErrNotRegistered.
func (v *projectVisibility) webProjects(ctx context.Context, caller coreaccess.Caller) ([]WebProject, error) {
	registered, err := v.accounts.IsRegistered(ctx, caller.Email)
	if err != nil || !registered {
		return nil, applications.ErrNotRegistered
	}
	return v.visible(ctx, caller)
}

// visible returns the projects caller can see. Whether caller administers the
// server is asked again, so a directory failure is reported rather than read
// as "not an administrator".
func (v *projectVisibility) visible(ctx context.Context, caller coreaccess.Caller) ([]WebProject, error) {
	isAdmin, err := v.accounts.IsAdmin(ctx, caller.Email)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", applications.ErrProjectAccessUnavailable, err)
	}
	metas, err := v.projects.ListVisible(ctx, caller.Email, isAdmin)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", applications.ErrProjectAccessUnavailable, err)
	}
	projects := make([]WebProject, 0, len(metas))
	for _, meta := range metas {
		projects = append(projects, WebProject{ID: string(meta.ID), Slug: meta.Slug})
	}
	return projects, nil
}

// projectIDs returns the ids of the projects caller can see, taking caller's
// administrator flag as recorded, or none without the directories.
func (v *projectVisibility) projectIDs(ctx context.Context, caller coreaccess.Caller) ([]string, error) {
	if !v.available() {
		return nil, nil
	}
	metas, err := v.projects.ListVisible(ctx, caller.Email, caller.IsAdmin)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(metas))
	for _, meta := range metas {
		ids = append(ids, string(meta.ID))
	}
	return ids, nil
}
