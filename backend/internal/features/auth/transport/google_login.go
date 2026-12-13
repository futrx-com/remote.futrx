package transport

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// googleLoginHandler runs the Google sign-in round-trip.
type googleLoginHandler struct {
	service *service.Service
}

// RegisterRoutes mounts /auth/google/login and /auth/google/callback on mux.
func (h *googleLoginHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/google/login", h.login)
	mux.HandleFunc("/auth/google/callback", h.callback)
}

// login starts Google sign-in: it remembers a safe return_to and a fresh
// OAuth state in cookies and redirects to Google's consent page.
func (h *googleLoginHandler) login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	stateBytes := make([]byte, 16)
	if _, err := crand.Read(stateBytes); err != nil {
		http.Error(w, "rand", http.StatusInternalServerError)
		return
	}
	state := base64.RawURLEncoding.EncodeToString(stateBytes)
	http.SetCookie(w, &http.Cookie{
		Name: auth.StateCookieName, Value: state,
		Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		MaxAge: 600,
	})

	if returnTo := r.URL.Query().Get("return_to"); returnTo != "" && coretransport.IsSafeReturnTo(returnTo, h.service.BaseURL()) {
		http.SetCookie(w, &http.Cookie{
			Name: auth.ReturnToCookieName, Value: returnTo,
			Path: "/", Domain: h.service.CookieDomain(),
			HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
			MaxAge: 600,
		})
	}

	authURL, err := h.service.AuthCodeURL(state)
	if err != nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	http.Redirect(w, r, authURL, http.StatusFound)
}

// callback finishes Google sign-in: it checks the OAuth state, signs the
// account in or sends it to the second-factor challenge, and redirects home or
// to the remembered return_to. Refusals redirect with an error code.
func (h *googleLoginHandler) callback(w http.ResponseWriter, r *http.Request) {
	stateCookie, err := r.Cookie(auth.StateCookieName)
	if err != nil || r.URL.Query().Get("state") != stateCookie.Value {
		http.Error(w, "bad oauth state - try logging in again", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.StateCookieName, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := h.service.CompleteGoogleLogin(ctx, code, localClientIP(r), r.UserAgent())
	if err != nil {
		var notInvited service.NotInvitedError
		if errors.As(err, &notInvited) {
			loginURL := h.service.BaseURL() + "/?error=not-invited&email=" + url.QueryEscape(notInvited.Email)
			http.Redirect(w, r, loginURL, http.StatusFound)
			return
		}
		if errors.Is(err, auth.ErrLocalAdminPasswordOnly) {
			http.Redirect(w, r, h.service.BaseURL()+"/?error=admin-password", http.StatusFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if result.PasswordChangeRequired {
		setPasswordChangeCookie(w, h.service, result.PasswordChangeToken)
		http.Redirect(w, r, h.service.BaseURL()+"/?passwordChangeRequired=1", http.StatusFound)
		return
	}
	if !result.Completed {
		setPendingCookie(w, h.service, result.PendingToken)
		http.Redirect(w, r, h.service.BaseURL()+"/?twoFactorRequired=1", http.StatusFound)
		return
	}

	setSessionCookie(w, h.service, result.CookieValue)

	target := "/"
	if cookie, err := r.Cookie(auth.ReturnToCookieName); err == nil && coretransport.IsSafeReturnTo(cookie.Value, h.service.BaseURL()) {
		target = cookie.Value
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.ReturnToCookieName, Path: "/", Domain: h.service.CookieDomain(), MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, target, http.StatusFound)
}
