package auth

import (
	"context"
	"errors"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

var (
	ErrAuthenticationRequired = errors.New("authentication required")
	ErrProjectNotFound        = errors.New("no such project")
	ErrProjectAccessDenied    = errors.New("forbidden - not a member of this project")
	ErrAccountNotAuthorized   = errors.New("account not authorized")
)

type ProjectAccess interface {
	GetBySlug(ctx context.Context, slug string) (projectservice.Meta, error)
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

type AccessVerifier struct {
	workspaceAccess *workspaceaccessservice.Service
	auth            *Service
	projects        ProjectAccess
}

func NewAccessVerifier(auth *Service, projects ProjectAccess) *AccessVerifier {
	return &AccessVerifier{auth: auth, projects: projects}
}

func (v *AccessVerifier) Verify(ctx context.Context, sessionCookie, projectSlug string) error {
	session, sessionErr := v.auth.CurrentSession(ctx, sessionCookie)
	authenticated := sessionErr == nil && session != nil

	if projectSlug != "" && v.projects != nil {
		if !authenticated {
			return ErrAuthenticationRequired
		}
		project, err := v.projects.GetBySlug(ctx, projectSlug)
		if err != nil {
			return ErrProjectNotFound
		}
		isAdmin, _ := v.auth.IsAdmin(ctx, session.Email)
		if !isAdmin {
			hasAccess, _ := v.projects.HasAccess(ctx, project.ID, session.Email)
			if !hasAccess {
				return ErrProjectAccessDenied
			}
		}
		return nil
	}

	if !authenticated {
		return ErrAuthenticationRequired
	}
	registered, _ := v.auth.IsRegistered(ctx, session.Email)
	if !registered {
		return ErrAccountNotAuthorized
	}
	return nil
}

// WithWorkspaceAccess supplies the checks VerifyWorkspace applies after
// membership. Without it every preview capability is refused to users.
func (v *AccessVerifier) WithWorkspaceAccess(access *workspaceaccessservice.Service) *AccessVerifier {
	v.workspaceAccess = access
	return v
}

// VerifyWorkspace repeats authentication and membership at the preview proxy
// boundary, then evaluates the current policy with the validated session actor.
func (v *AccessVerifier) VerifyWorkspace(ctx context.Context, cookie, slug, capability string) error {
	if err := v.Verify(ctx, cookie, slug); err != nil {
		return err
	}
	session, err := v.auth.CurrentSession(ctx, cookie)
	if err != nil || session == nil {
		return ErrAuthenticationRequired
	}
	registered, err := v.auth.IsRegistered(ctx, session.Email)
	if err != nil {
		return err
	}
	if !registered {
		return ErrAccountNotAuthorized
	}
	if v.projects == nil || slug == "" {
		return ErrProjectNotFound
	}
	project, err := v.projects.GetBySlug(ctx, slug)
	if err != nil {
		return ErrProjectNotFound
	}
	ctx = rbac.ContextWithActor(ctx, rbac.UserActor(session.Email))
	if capability == workspaceaccess.IDE {
		return v.workspaceAccess.RequireIDE(ctx, string(project.ID))
	}
	return v.workspaceAccess.RequireTool(ctx, capability, string(project.ID))
}
