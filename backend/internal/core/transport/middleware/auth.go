// Package middleware holds the handlers the server wraps every request in:
// browser origin isolation, and the auth middleware that gates the API and
// records who is calling. It is a subpackage of core/transport because
// core/audit, which the auth middleware records the caller with, imports
// core/transport.
package middleware

import (
	"context"
	"net/http"
	"strings"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// Auth gates the API and the WebSockets behind a registered browser session
// and records who is calling: the caller features read with
// coretransport.RequireCaller, the audit caller, and the permission actor.
// It can also hold the API closed until the local administrator is set up
// and an AI provider is signed in.
type Auth struct {
	sessions              Sessions
	localAdminConfigured  func() bool
	providerAuthenticated func() bool
	providerAuthPrefixes  []string
}

// Sessions is the auth feature as the middleware sees it: the browser
// session a request carries, and who is an administrator or registered.
type Sessions interface {
	// Session returns the email and subject of the session r carries, or an
	// error when it carries none.
	Session(r *http.Request) (email, sub string, err error)
	// IsAdmin reports whether email is an administrator.
	IsAdmin(ctx context.Context, email string) (bool, error)
	// IsRegistered reports whether email belongs to a registered user.
	IsRegistered(ctx context.Context, email string) (bool, error)
}

// NewAuth returns the auth middleware over sessions.
func NewAuth(sessions Sessions) *Auth {
	return &Auth{sessions: sessions}
}

// RequireLocalAdminSetup keeps the API closed, with 428, until configured
// reports that the local administrator is set up.
func (m *Auth) RequireLocalAdminSetup(configured func() bool) *Auth {
	m.localAdminConfigured = configured
	return m
}

// RequireProviderLogin keeps application APIs closed until the configured
// agent-catalog readiness policy succeeds. Agent auth/status routes remain
// open so an authenticated administrator can complete onboarding; readiness
// may also come from a catalog-declared no-auth gate module.
func (m *Auth) RequireProviderLogin(authenticated func() bool, allowedPrefixes ...string) *Auth {
	m.providerAuthenticated = authenticated
	m.providerAuthPrefixes = append([]string(nil), allowedPrefixes...)
	return m
}

// Wrap gates /api/ and /ws: a request without a session is refused with
// 401, as is one whose account is not registered. Other requests pass
// through; those under /auth/ carry the network half of the audit caller.
func (m *Auth) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/ws") {
			// Sign-in, sign-out, and the OAuth round-trip are auditable but
			// ungated. They get the network half of the caller here; their own
			// handlers supply the identity, because a login request is exactly
			// the one with no session to resolve it from.
			if strings.HasPrefix(path, "/auth/") {
				r = coreaudit.WithRequestCaller(r, coreaudit.RequestCaller(r))
			}
			next.ServeHTTP(w, r)
			return
		}
		if path == "/auth/me" || strings.HasPrefix(path, "/auth/") {
			next.ServeHTTP(w, r)
			return
		}

		email, sub, err := m.sessions.Session(r)
		if err != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		// Admin implies registered, so the common admin path still costs one
		// directory lookup while every request gains the actor fields the
		// audit log needs.
		isAdmin, _ := m.sessions.IsAdmin(r.Context(), email)
		registered := isAdmin
		if !registered {
			registered, _ = m.sessions.IsRegistered(r.Context(), email)
		}
		if !registered {
			http.Error(w, "account not authorized", http.StatusUnauthorized)
			return
		}
		caller := coreaudit.RequestCaller(r)
		caller.Actor = coreaudit.Actor{
			Email:   email,
			Sub:     sub,
			IsAdmin: isAdmin,
		}
		r = coreaudit.WithRequestCaller(r, caller)
		// Feature handlers read who is calling from the context instead of
		// looking the session up again.
		r = r.WithContext(coretransport.WithCaller(r.Context(), coreaccess.Caller{
			Email:   strings.ToLower(strings.TrimSpace(email)),
			Sub:     sub,
			IsAdmin: isAdmin,
		}))
		if m.localAdminConfigured != nil && !m.localAdminConfigured() {
			http.Error(w, "local administrator setup required", http.StatusPreconditionRequired)
			return
		}
		if m.providerAuthenticated != nil && !m.providerAuthenticated() && !m.isProviderAuthPath(path) {
			http.Error(w, "AI provider authentication required", http.StatusPreconditionRequired)
			return
		}
		// Services authorize by the actor in the context, so it is attached only
		// here, after the session and registration are verified, and always
		// from the session, never from anything the client sent.
		actor := coreaccess.UserActor(email)
		next.ServeHTTP(w, r.WithContext(coreaccess.ContextWithActor(r.Context(), actor)))
	})
}

// Identify records who is calling on routes Wrap does not guard: the
// application launch route and the application origins, which are served
// before platform routing. A request with a valid session gets the same
// caller and actor Wrap attaches, whether or not the account is still
// registered; every request passes through, and the handler decides what an
// anonymous or unregistered caller gets.
func (m *Auth) Identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		email, sub, err := m.sessions.Session(r)
		if err == nil && strings.TrimSpace(email) != "" {
			isAdmin, _ := m.sessions.IsAdmin(r.Context(), email)
			ctx := coretransport.WithCaller(r.Context(), coreaccess.Caller{
				Email:   strings.ToLower(strings.TrimSpace(email)),
				Sub:     sub,
				IsAdmin: isAdmin,
			})
			r = r.WithContext(coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email)))
		}
		next.ServeHTTP(w, r)
	})
}

// isProviderAuthPath reports whether path stays open before an AI provider
// is signed in.
func (m *Auth) isProviderAuthPath(path string) bool {
	for _, prefix := range m.providerAuthPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
