package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// AccessService is the caller's view of the chats: administrators see every
// chat, anyone else the chats outside a project and those in projects they
// are a member of.
type AccessService struct {
	chats    *Service
	projects ProjectAccess
}

// ProjectAccess says whether a user is a member of a project. The project
// service implements it.
type ProjectAccess interface {
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

// ProjectLister lists the projects a caller may see. The project service
// implements it beside ProjectAccess.
type ProjectLister interface {
	ListVisible(ctx context.Context, email string, isAdmin bool) ([]projectservice.Meta, error)
}

// NewAccessService returns the callers' view of chats, deciding project
// membership with projects. Without projects, everyone sees every chat but
// only administrators reach a project's chats.
func NewAccessService(chats *Service, projects ProjectAccess) *AccessService {
	return &AccessService{chats: chats, projects: projects}
}

// List returns the chats the caller may see.
func (s *AccessService) List(ctx context.Context, email string, isAdmin bool) ([]Meta, error) {
	metas, err := s.chats.List(ctx)
	if err != nil {
		return nil, err
	}
	if isAdmin || s.projects == nil {
		return metas, nil
	}
	visible := make([]Meta, 0, len(metas))
	for _, meta := range metas {
		if meta.ProjectID == "" {
			visible = append(visible, meta)
			continue
		}
		hasAccess, err := s.projects.HasAccess(ctx, projectservice.ID(meta.ProjectID), email)
		if err == nil && hasAccess {
			visible = append(visible, meta)
		}
	}
	return visible, nil
}

// Create creates a chat, in a project only for its members and
// administrators.
func (s *AccessService) Create(ctx context.Context, input CreateInput, email string, isAdmin bool) (Meta, error) {
	if input.ProjectID != "" {
		hasAccess, err := s.canAccessProject(ctx, projectservice.ID(input.ProjectID), email, isAdmin)
		if err != nil {
			return Meta{}, err
		}
		if !hasAccess {
			return Meta{}, chat.ErrProjectMembershipRequired
		}
	}
	return s.chats.Create(ctx, input)
}

// Get returns the chat if the caller may see it.
func (s *AccessService) Get(ctx context.Context, id ID, email string, isAdmin bool) (Meta, error) {
	meta, err := s.chats.Get(ctx, id)
	if err != nil {
		return Meta{}, err
	}
	if meta.ProjectID == "" {
		return meta, nil
	}
	hasAccess, err := s.canAccessProject(ctx, projectservice.ID(meta.ProjectID), email, isAdmin)
	if err != nil {
		return Meta{}, err
	}
	if !hasAccess {
		return Meta{}, chat.ErrProjectAccessDenied
	}
	return meta, nil
}

// VisibleProjects returns the projects the caller may see, which a search
// narrowed by project needs; nil when the project service cannot list them.
func (s *AccessService) VisibleProjects(ctx context.Context, email string, isAdmin bool) ([]projectservice.Meta, error) {
	lister, ok := s.projects.(ProjectLister)
	if !ok {
		return nil, nil
	}
	return lister.ListVisible(ctx, email, isAdmin)
}

// HasProjectAccess reports whether email is a member of the project; never
// without the project service.
func (s *AccessService) HasProjectAccess(ctx context.Context, id ProjectID, email string) (bool, error) {
	if s.projects == nil {
		return false, nil
	}
	return s.projects.HasAccess(ctx, projectservice.ID(id), email)
}

// canAccessProject reports whether the caller may reach the project:
// administrators always, anyone else when they are a member.
func (s *AccessService) canAccessProject(
	ctx context.Context,
	id projectservice.ID,
	email string,
	isAdmin bool,
) (bool, error) {
	if isAdmin {
		return true, nil
	}
	if s.projects == nil || email == "" {
		return false, nil
	}
	return s.projects.HasAccess(ctx, id, email)
}
