package httpmiddleware

import (
	"net/http"
	"strings"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

type Auth struct {
	auth                  *authservice.Service
	principal             *httptransport.PrincipalResolver
	localAdminConfigured  func() bool
	providerAuthenticated func() bool
	providerAuthPrefixes  []string
}

func (m *Auth) RequireLocalAdminSetup(configured func() bool) *Auth {
	m.localAdminConfigured = configured
	return m
}

func NewAuth(auth *authservice.Service) *Auth {
	return &Auth{auth: auth, principal: httptransport.NewPrincipalResolver(auth)}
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

func (m *Auth) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/ws") {
			// Sign-in, sign-out, and the OAuth round-trip are auditable but
			// ungated. They get the network half of the caller here; their own
			// handlers supply the identity, because a login request is exactly
			// the one with no session to resolve it from.
			if strings.HasPrefix(path, "/auth/") {
				r = httptransport.WithAuditCaller(r, httptransport.AuditCallerFromRequest(r))
			}
			next.ServeHTTP(w, r)
			return
		}
		if path == "/auth/me" || strings.HasPrefix(path, "/auth/") {
			next.ServeHTTP(w, r)
			return
		}

		session, err := m.principal.Session(r)
		if err != nil {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		// Admin implies registered, so the common admin path still costs one
		// directory lookup while every request gains the actor fields the
		// audit log needs.
		isAdmin, _ := m.auth.IsAdmin(r.Context(), session.Email)
		registered := isAdmin
		if !registered {
			registered, _ = m.auth.IsRegistered(r.Context(), session.Email)
		}
		if !registered {
			http.Error(w, "account not authorized", http.StatusUnauthorized)
			return
		}
		caller := httptransport.AuditCallerFromRequest(r)
		caller.Actor = serviceaudit.Actor{
			Email:   session.Email,
			Sub:     session.Sub,
			IsAdmin: isAdmin,
		}
		r = httptransport.WithAuditCaller(r, caller)
		// Feature handlers read who is calling from the context instead of
		// looking the session up again.
		r = r.WithContext(coretransport.WithCaller(r.Context(), coreaccess.Caller{
			Email:   strings.ToLower(strings.TrimSpace(session.Email)),
			Sub:     session.Sub,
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
		actor := permission.UserActor(session.Email)
		next.ServeHTTP(w, r.WithContext(permission.ContextWithActor(r.Context(), actor)))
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
		session, err := m.principal.Session(r)
		if err == nil && session != nil && strings.TrimSpace(session.Email) != "" {
			isAdmin, _ := m.auth.IsAdmin(r.Context(), session.Email)
			ctx := coretransport.WithCaller(r.Context(), coreaccess.Caller{
				Email:   strings.ToLower(strings.TrimSpace(session.Email)),
				Sub:     session.Sub,
				IsAdmin: isAdmin,
			})
			r = r.WithContext(permission.ContextWithActor(ctx, permission.UserActor(session.Email)))
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Auth) isProviderAuthPath(path string) bool {
	for _, prefix := range m.providerAuthPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
