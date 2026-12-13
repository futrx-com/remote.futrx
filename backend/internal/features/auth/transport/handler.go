package transport

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// Handler serves the sign-in, sign-out, two-factor, Google configuration, and
// Security tab routes. It composes the independent flows behind one
// RegisterRoutes.
type Handler struct {
	googleLogin  *googleLoginHandler
	local        *localAuthHandler
	twoFactor    *authTwoFactorHandler
	session      *authSessionHandler
	googleConfig *googleConfigHandler
	security     *securityHandler
}

// New returns a Handler for svc. The password and second-factor routes share
// one failed-attempt limiter.
func New(svc *service.Service) *Handler {
	loginLimiter := newLocalLoginLimiter()
	return &Handler{
		googleLogin:  &googleLoginHandler{service: svc},
		local:        &localAuthHandler{service: svc, logins: loginLimiter},
		twoFactor:    &authTwoFactorHandler{service: svc, limiter: loginLimiter},
		session:      &authSessionHandler{service: svc},
		googleConfig: &googleConfigHandler{service: svc},
		security:     &securityHandler{service: svc, passwordChanges: newLocalLoginLimiter()},
	}
}

// RegisterRoutes mounts every auth route on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	h.googleLogin.RegisterRoutes(mux)
	h.local.RegisterRoutes(mux)
	h.twoFactor.RegisterRoutes(mux)
	h.session.RegisterRoutes(mux)
	h.googleConfig.RegisterRoutes(mux)
	h.security.RegisterRoutes(mux)
}
