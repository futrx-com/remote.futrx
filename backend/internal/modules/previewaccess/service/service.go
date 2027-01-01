// Package service is the preview access module's business logic: who may
// reach a project's dev URLs, through a session, project membership, the
// workspace access policy, or a public share link.
//
// The module's constants and errors are in the previewaccess package one
// folder up. Code outside the module imports this package as
// previewaccessservice.
package service

import (
	"context"
	"net/url"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/projectshare"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/modules/projectshare/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
)

// Service answers the edge proxy's question for a request to the platform or
// a project's preview host: may it through?
type Service struct {
	sessions  Sessions
	projects  Projects
	workspace *workspaceaccessservice.Service
	shares    Shares
	// applications is nil without installed applications.
	applications Applications
}

// Sessions is what the check needs from sign-in: the platform's base URL, the
// session a cookie carries, the caller's standing in the user directory, and
// the signed share passes a share token is exchanged for. The auth service
// implements it.
type Sessions interface {
	BaseURL() string
	CurrentSession(ctx context.Context, cookieValue string) (*authservice.Session, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
	IsRegistered(ctx context.Context, email string) (bool, error)
	SignSharePass(pass authservice.SharePass) string
	VerifySharePass(cookieValue string) (*authservice.SharePass, error)
}

// Projects is the project lookup the check needs: resolving a preview host's
// slug and checking whether an email has access to the project. The project
// service implements it.
type Projects interface {
	GetBySlug(ctx context.Context, slug string) (project.Meta, error)
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
}

// Shares is the slice of the share link service the check needs. The
// projectshare service implements it.
type Shares interface {
	ShareablePort(port int) error
	Validate(ctx context.Context, slug string, port int, token string) (projectshareservice.AuthorizationGrant, bool)
	Allows(ctx context.Context, slug string, port int, id projectshare.ID) bool
}

// Applications checks the caller carried by ctx against the installed
// applications that answer on port in a project. A refusal is a
// previewaccess.ErrApplicationDenied.
type Applications interface {
	AuthorizePort(ctx context.Context, projectID string, port int) error
}

// Option configures an optional collaborator.
type Option func(*Service)

// New returns a Service that checks sessions with sessions and project access
// with projects. Without projects every host is checked as the main
// application.
func New(sessions Sessions, projects Projects, options ...Option) *Service {
	service := &Service{sessions: sessions, projects: projects}
	for _, option := range options {
		option(service)
	}
	return service
}

// WithWorkspaceAccess supplies the policy checks the workspace tool ports
// apply after membership. Without it every workspace tool is refused.
func WithWorkspaceAccess(workspace *workspaceaccessservice.Service) Option {
	return func(s *Service) { s.workspace = workspace }
}

// WithShares lets public share links admit visitors to a preview port.
// Without it preview hosts need a session.
func WithShares(shares Shares) Option {
	return func(s *Service) { s.shares = shares }
}

// WithApplications applies the permissions of an installed application to the
// preview address of its port. Without it project membership is enough.
func WithApplications(applications Applications) Option {
	return func(s *Service) { s.applications = applications }
}

// BaseURL returns the platform's base URL.
func (s *Service) BaseURL() string {
	return s.sessions.BaseURL()
}

// MatchPreviewHost resolves a lower-cased forwarded host to the project slug
// and port behind a <slug>--<port>.dev.<base> preview URL. Anything else
// yields an empty slug, which keeps the caller on the session-only path.
func (s *Service) MatchPreviewHost(host string) (string, int) {
	return parsePreviewHost(host, s.sessions.BaseURL())
}

// CanShare reports whether a share link may admit a request to slug's port:
// only preview hosts take share links, never on a workspace tool port or a
// port the share service refuses.
func (s *Service) CanShare(slug string, port int) bool {
	if slug == "" || capabilityFor(port) != "" || s.shares == nil || s.sessions == nil {
		return false
	}
	return s.shares.ShareablePort(port) == nil
}

// SplitShareToken returns the share token uri carries and uri without it.
// The token is "" when uri carries none, and uri is then returned unchanged.
func (s *Service) SplitShareToken(uri url.URL) (string, url.URL) {
	token := uri.Query().Get(projectshare.QueryParam)
	if token == "" {
		return "", uri
	}
	query := uri.Query()
	query.Del(projectshare.QueryParam)
	uri.RawQuery = query.Encode()
	return token, uri
}

// AcceptShareToken validates token for exactly this slug and port and, when
// it is a live link, signs the share pass it is exchanged for.
func (s *Service) AcceptShareToken(ctx context.Context, slug string, port int, token string) (Grant, bool) {
	if s.shares == nil || s.sessions == nil {
		return Grant{}, false
	}
	granted, ok := s.shares.Validate(ctx, slug, port, token)
	if !ok {
		return Grant{}, false
	}
	expires := time.UnixMilli(granted.ExpiresAt)
	pass := s.sessions.SignSharePass(authservice.SharePass{
		Slug:    slug,
		Port:    port,
		ShareID: string(granted.ID),
		Exp:     expires.Unix(),
	})
	return Grant{Pass: pass, ExpiresAt: expires}, true
}

// AllowsSharePass reports whether the share cookie value is a valid pass for
// this slug and port whose link is still live. The link is re-read on every
// request, so a revoked link stops working at once.
func (s *Service) AllowsSharePass(ctx context.Context, cookieValue, slug string, port int) bool {
	if s.shares == nil || s.sessions == nil {
		return false
	}
	pass, err := s.sessions.VerifySharePass(cookieValue)
	if err != nil || pass == nil || pass.Slug != slug || pass.Port != port {
		return false
	}
	return s.shares.Allows(ctx, slug, port, projectshare.ID(pass.ShareID))
}

// AuthorizeSession checks the session in sessionCookie for slug's port, or
// for the main application when slug is empty. A workspace tool port also
// needs the tool's permission, and the port of an installed application what
// that application requires. A refusal by the workspace policy is marked with
// previewaccess.ErrWorkspaceDenied.
func (s *Service) AuthorizeSession(ctx context.Context, sessionCookie, slug string, port int) error {
	if capability := capabilityFor(port); capability != "" {
		return classifyAccessError(s.verifyWorkspace(ctx, sessionCookie, slug, capability))
	}
	if err := s.verify(ctx, sessionCookie, slug); err != nil {
		return classifyAccessError(err)
	}
	if slug == "" || s.projects == nil || s.applications == nil {
		return nil
	}
	return s.verifyApplication(ctx, sessionCookie, slug, port)
}

// verifyApplication applies what the application on port requires to a caller
// that verify admitted to the project.
func (s *Service) verifyApplication(ctx context.Context, sessionCookie, slug string, port int) error {
	session, err := s.sessions.CurrentSession(ctx, sessionCookie)
	if err != nil || session == nil {
		return previewaccess.ErrAuthenticationRequired
	}
	project, err := s.projects.GetBySlug(ctx, slug)
	if err != nil {
		return previewaccess.ErrProjectNotFound
	}
	ctx = coreaccess.ContextWithActor(ctx, coreaccess.UserActor(session.Email))
	return s.applications.AuthorizePort(ctx, string(project.ID), port)
}

// verify requires a valid session in sessionCookie. For a projectSlug the
// caller must be an admin or have project access; otherwise the account must
// be registered. Each failure returns the matching previewaccess error.
func (s *Service) verify(ctx context.Context, sessionCookie, projectSlug string) error {
	session, sessionErr := s.sessions.CurrentSession(ctx, sessionCookie)
	authenticated := sessionErr == nil && session != nil

	if projectSlug != "" && s.projects != nil {
		if !authenticated {
			return previewaccess.ErrAuthenticationRequired
		}
		project, err := s.projects.GetBySlug(ctx, projectSlug)
		if err != nil {
			return previewaccess.ErrProjectNotFound
		}
		isAdmin, _ := s.sessions.IsAdmin(ctx, session.Email)
		if !isAdmin {
			hasAccess, _ := s.projects.HasAccess(ctx, project.ID, session.Email)
			if !hasAccess {
				return previewaccess.ErrProjectAccessDenied
			}
		}
		return nil
	}

	if !authenticated {
		return previewaccess.ErrAuthenticationRequired
	}
	registered, _ := s.sessions.IsRegistered(ctx, session.Email)
	if !registered {
		return previewaccess.ErrAccountNotAuthorized
	}
	return nil
}

// verifyWorkspace repeats authentication and membership at the preview proxy
// boundary, then evaluates the current policy with the validated session actor.
func (s *Service) verifyWorkspace(ctx context.Context, cookie, slug, capability string) error {
	if err := s.verify(ctx, cookie, slug); err != nil {
		return err
	}
	session, err := s.sessions.CurrentSession(ctx, cookie)
	if err != nil || session == nil {
		return previewaccess.ErrAuthenticationRequired
	}
	registered, err := s.sessions.IsRegistered(ctx, session.Email)
	if err != nil {
		return err
	}
	if !registered {
		return previewaccess.ErrAccountNotAuthorized
	}
	if s.projects == nil || slug == "" {
		return previewaccess.ErrProjectNotFound
	}
	project, err := s.projects.GetBySlug(ctx, slug)
	if err != nil {
		return previewaccess.ErrProjectNotFound
	}
	ctx = coreaccess.ContextWithActor(ctx, coreaccess.UserActor(session.Email))
	if capability == workspaceaccess.IDE {
		return s.workspace.RequireIDE(ctx, string(project.ID))
	}
	return s.workspace.RequireTool(ctx, capability, string(project.ID))
}
