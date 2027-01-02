package transport

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

// Handler serves the sign-in, sign-out, two-factor, Google configuration, and
// Security tab routes. It composes the independent flows behind one
// RegisterRoutes.
type Handler struct {
	googleLogin  *googleLoginHandler
	appleLogin   *appleLoginHandler
	local        *localAuthHandler
	twoFactor    *authTwoFactorHandler
	session      *authSessionHandler
	googleConfig *googleConfigHandler
	security     *securityHandler
}

// New returns a Handler for svc. The password and second-factor routes share
// one failed-attempt limiter.
func New(svc *service.Service, provider *service.AppleAuthenticator) *Handler {
	loginLimiter := newLocalLoginLimiter()
	var apple *appleLoginHandler
	if provider != nil {
		apple = &appleLoginHandler{
			service: svc, provider: provider,
			attempts: newBrowserSignIn(svc, "Apple", "/auth/apple/login"),
		}
	}
	return &Handler{
		appleLogin: apple,
		googleLogin: &googleLoginHandler{
			service:  svc,
			attempts: newBrowserSignIn(svc, "Google", "/auth/google/login"),
		},
		local:        &localAuthHandler{service: svc, logins: loginLimiter},
		twoFactor:    &authTwoFactorHandler{service: svc, limiter: loginLimiter},
		session:      &authSessionHandler{service: svc, appleOAuthEnabled: apple != nil},
		googleConfig: &googleConfigHandler{service: svc},
		security:     &securityHandler{service: svc, passwordChanges: newLocalLoginLimiter()},
	}
}

// RegisterRoutes mounts every auth route on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	h.googleLogin.RegisterRoutes(mux)
	if h.appleLogin != nil {
		h.appleLogin.registerRoutes(mux)
	}
	h.local.RegisterRoutes(mux)
	h.twoFactor.RegisterRoutes(mux)
	h.session.RegisterRoutes(mux)
	h.googleConfig.RegisterRoutes(mux)
	h.security.RegisterRoutes(mux)
}
