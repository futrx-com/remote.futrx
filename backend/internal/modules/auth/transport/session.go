package transport

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

// authSessionHandler serves sign-out and the sign-in status.
type authSessionHandler struct {
	service           *service.Service
	appleOAuthEnabled bool
}

// RegisterRoutes mounts /auth/logout and /auth/me on mux.
func (h *authSessionHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/logout", h.logout)
	mux.HandleFunc("/auth/me", h.me)
}

// logout ends the caller's session, clears the session cookie on the base
// domain and on the host itself, and sends the browser home.
func (h *authSessionHandler) logout(w http.ResponseWriter, r *http.Request) {
	h.service.Logout(r.Context(), SessionToken(r))
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Path: "/", Domain: h.service.CookieDomain(), MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name: auth.SessionCookieName, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/", http.StatusFound)
}

// me answers with the caller's sign-in status.
func (h *authSessionHandler) me(w http.ResponseWriter, r *http.Request) {
	status := h.service.Status(r.Context(), SessionToken(r))
	status.AppleOAuthEnabled = h.appleOAuthEnabled
	coretransport.SendJSON(w, http.StatusOK, status)
}
