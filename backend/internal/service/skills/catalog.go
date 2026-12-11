package skills

import "github.com/futrx-com/remote.futrx.com/internal/features/project"

import (
	"context"
	"errors"
	"strings"

	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

var (
	ErrProjectLookupUnavailable = errors.New("project lookup unavailable")
	ErrProjectNotFound          = errors.New("project not found")
	ErrAuthenticationRequired   = errors.New("authentication required")
	ErrProjectAccessDenied      = errors.New("project access denied")
)

type ProjectCatalog interface {
	Get(ctx context.Context, id projectservice.ID) (projectservice.Meta, error)
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

type Authorizer interface {
	CurrentSession(ctx context.Context, cookieValue string) (*authservice.Session, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

type ListQuery struct {
	Provider      Provider
	ProjectID     projectservice.ID
	SessionCookie string
}

type Catalog struct {
	skills   *Service
	projects ProjectCatalog
	auth     Authorizer
}

func NewCatalog(skills *Service, projects ProjectCatalog, auth Authorizer) *Catalog {
	return &Catalog{skills: skills, projects: projects, auth: auth}
}

func (c *Catalog) List(ctx context.Context, query ListQuery) ([]Skill, error) {
	scope := harnessmodule.ScopeHost
	if query.ProjectID != "" {
		scope = harnessmodule.ScopeProject
	}
	provider := query.Provider
	if provider == "" {
		provider = c.skills.DefaultProvider(scope)
	}

	workspacePath := ""
	if query.ProjectID != "" {
		if c.projects == nil || c.auth == nil {
			return nil, ErrProjectLookupUnavailable
		}
		meta, err := c.projects.Get(ctx, query.ProjectID)
		if err != nil {
			if errors.Is(err, project.ErrNotFound) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
		session, err := c.auth.CurrentSession(ctx, query.SessionCookie)
		if err != nil || session == nil {
			return nil, ErrAuthenticationRequired
		}
		email := strings.ToLower(strings.TrimSpace(session.Email))
		if email == "" {
			return nil, ErrAuthenticationRequired
		}
		isAdmin, _ := c.auth.IsAdmin(ctx, email)
		if !isAdmin {
			hasAccess, _ := c.projects.HasAccess(ctx, meta.ID, email)
			if !hasAccess {
				return nil, ErrProjectAccessDenied
			}
		}
		workspacePath = meta.Cwd
	}

	return c.skills.List(ctx, provider, workspacePath)
}
