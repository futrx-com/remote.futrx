package service

import (
	"context"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// AccessVerifier decides whether a session cookie may reach the API, a project,
// or a project's workspace preview.
type AccessVerifier struct {
	workspaceAccess *workspaceaccessservice.Service
	auth            *Service
	projects        ProjectAccess
}

// ProjectAccess is the project lookup AccessVerifier needs: resolving a slug
// and checking whether an email has access to a project.
type ProjectAccess interface {
	GetBySlug(ctx context.Context, slug string) (projectservice.Meta, error)
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

// NewAccessVerifier returns an AccessVerifier that checks sessions with auth
// and project access with projects.
func NewAccessVerifier(auth *Service, projects ProjectAccess) *AccessVerifier {
	return &AccessVerifier{auth: auth, projects: projects}
}

// Verify requires a valid session in sessionCookie. For a projectSlug the
// caller must be an admin or have project access; otherwise the account must
// be registered. Each failure returns the matching auth error.
func (v *AccessVerifier) Verify(ctx context.Context, sessionCookie, projectSlug string) error {
	session, sessionErr := v.auth.CurrentSession(ctx, sessionCookie)
	authenticated := sessionErr == nil && session != nil

	if projectSlug != "" && v.projects != nil {
		if !authenticated {
			return auth.ErrAuthenticationRequired
		}
		project, err := v.projects.GetBySlug(ctx, projectSlug)
		if err != nil {
			return auth.ErrProjectNotFound
		}
		isAdmin, _ := v.auth.IsAdmin(ctx, session.Email)
		if !isAdmin {
			hasAccess, _ := v.projects.HasAccess(ctx, project.ID, session.Email)
			if !hasAccess {
				return auth.ErrProjectAccessDenied
			}
		}
		return nil
	}

	if !authenticated {
		return auth.ErrAuthenticationRequired
	}
	registered, _ := v.auth.IsRegistered(ctx, session.Email)
	if !registered {
		return auth.ErrAccountNotAuthorized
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
		return auth.ErrAuthenticationRequired
	}
	registered, err := v.auth.IsRegistered(ctx, session.Email)
	if err != nil {
		return err
	}
	if !registered {
		return auth.ErrAccountNotAuthorized
	}
	if v.projects == nil || slug == "" {
		return auth.ErrProjectNotFound
	}
	project, err := v.projects.GetBySlug(ctx, slug)
	if err != nil {
		return auth.ErrProjectNotFound
	}
	ctx = coreaccess.ContextWithActor(ctx, coreaccess.UserActor(session.Email))
	if capability == workspaceaccess.IDE {
		return v.workspaceAccess.RequireIDE(ctx, string(project.ID))
	}
	return v.workspaceAccess.RequireTool(ctx, capability, string(project.ID))
}
