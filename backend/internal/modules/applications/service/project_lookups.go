package service

import (
	"context"
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// ProjectMembers keeps roster permission checks in the project service.
type ProjectMembers interface {
	HasAccess(context.Context, project.ID, string) (bool, error)
	ListAccess(context.Context, project.ID) ([]string, error)
}

// ProjectChats supplies metadata without loading transcripts.
type ProjectChats interface {
	List(context.Context) ([]chat.Meta, error)
	Get(context.Context, chat.ID) (chat.Meta, error)
}

// projectLookups resolves optional metadata inside the backend call deadline.
type projectLookups struct {
	accounts Accounts
	projects ProjectMembers
	chats    ProjectChats
}

// WithProjectLookups enables request-scoped directory reads for opted-in backends.
func WithProjectLookups(accounts Accounts, projects ProjectMembers, chats ProjectChats) Option {
	return func(s *settings) { s.lookups = projectLookups{accounts, projects, chats} }
}

// authorize checks the authenticated actor and current access to this installation.
func (l projectLookups) authorize(ctx context.Context, instance api.Instance, email string) error {
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || email == "" || actor.Email != coreaccess.NormalizeEmail(email) ||
		instance.Scope != applications.ScopeProject || instance.ProjectID == "" {
		return applications.ErrAccessDenied
	}
	if l.accounts == nil || l.projects == nil || l.chats == nil {
		return applications.ErrProjectAccessUnavailable
	}
	registered, err := l.accounts.IsRegistered(ctx, email)
	if err != nil || !registered {
		return applications.ErrAccessDenied
	}
	admin, err := l.accounts.IsAdmin(ctx, email)
	if err != nil {
		return applications.ErrProjectAccessUnavailable
	}
	if !admin {
		allowed, err := l.projects.HasAccess(ctx, project.ID(instance.ProjectID), email)
		if err != nil || !allowed {
			return applications.ErrAccessDenied
		}
	}
	return nil
}

// resolve ignores client-supplied project IDs. Lookup selectors are untrusted. Only the installed copy chooses the project.
func (l projectLookups) resolve(ctx context.Context, instance api.Instance, request api.Request) (*api.ProjectDirectory, error) {
	chats, wantChats := request.Query["remoteChats"]
	members, wantMembers := request.Query["remoteMembers"]
	if !wantChats && !wantMembers {
		return nil, nil
	}
	if err := l.authorize(ctx, instance, request.Caller.Email); err != nil {
		return nil, err
	}
	result := &api.ProjectDirectory{}
	if wantMembers {
		if len(members) != 1 || members[0] != "list" {
			return nil, applications.ErrAccessInvalid
		}
		roster, err := l.projects.ListAccess(ctx, project.ID(instance.ProjectID))
		if err != nil {
			return nil, applications.ErrAccessDenied
		}
		result.Members = roster
	}
	if wantChats {
		if len(chats) != 1 || chats[0] == "" || len(chats[0]) > 256 {
			return nil, applications.ErrAccessInvalid
		}
		rows, err := l.metadata(ctx, chats[0])
		if err != nil {
			return nil, applications.ErrProjectAccessUnavailable
		}
		for _, row := range rows {
			if string(row.ProjectID) == instance.ProjectID {
				result.Chats = append(result.Chats, api.ProjectChat{ID: string(row.ID), Title: row.Title})
			}
		}
	}
	return result, nil
}

// metadata reads a single chat directly unless the caller asked for the list.
func (l projectLookups) metadata(ctx context.Context, selector string) ([]chat.Meta, error) {
	if selector == "list" {
		return l.chats.List(ctx)
	}
	row, err := l.chats.Get(ctx, chat.ID(selector))
	if errors.Is(err, chat.ErrNotFound) || errors.Is(err, chat.ErrInvalidID) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return []chat.Meta{row}, nil
}
