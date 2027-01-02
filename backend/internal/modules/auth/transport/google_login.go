package transport

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

// googleLoginHandler runs the Google sign-in round-trip.
type googleLoginHandler struct {
	service  *service.Service
	attempts *browserSignIn
}

// RegisterRoutes mounts /auth/google/login and /auth/google/callback on mux,
// and the routes an app signs in with through another browser.
func (h *googleLoginHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/google/login", h.login)
	mux.HandleFunc("/auth/google/callback", h.callback)
	mux.HandleFunc("POST /auth/google/start", h.start)
	mux.HandleFunc("POST /auth/google/poll", h.attempts.poll)
}

// start creates a sign-in attempt, when Google sign-in is configured.
func (h *googleLoginHandler) start(w http.ResponseWriter, r *http.Request) {
	if !h.service.GoogleOAuthEnabled() {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "Google sign-in is not configured on this server.")
		return
	}
	h.attempts.start(w, r)
}

// login starts Google sign-in: it remembers a safe return_to and a fresh
// OAuth state in cookies and redirects to Google's consent page. With an
// app's attempt, it first asks for the attempt's code and carries the attempt
// in the state cookie.
func (h *googleLoginHandler) login(w http.ResponseWriter, r *http.Request) {
	var attempt string
	switch r.Method {
	case http.MethodGet:
		if id := r.URL.Query().Get("attempt"); id != "" {
			w.Header().Set("Cache-Control", "no-store")
			h.attempts.confirm(w, id)
			return
		}
	case http.MethodPost:
		id, ok := h.attempts.submitted(w, r)
		if !ok {
			return
		}
		attempt = id
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	stateBytes := make([]byte, 16)
	if _, err := crand.Read(stateBytes); err != nil {
		http.Error(w, "rand", http.StatusInternalServerError)
		return
	}
	state := base64.RawURLEncoding.EncodeToString(stateBytes)
	cookieState := state
	if attempt != "" {
		// The state is base64url, so the dot cannot belong to it.
		cookieState += "." + attempt
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.StateCookieName, Value: cookieState,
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
	var state, attempt string
	if err == nil {
		state, attempt, _ = strings.Cut(stateCookie.Value, ".")
	}
	if state == "" || r.URL.Query().Get("state") != state {
		http.Error(w, "bad oauth state - try logging in again", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: auth.StateCookieName, Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})

	code := r.URL.Query().Get("code")
	if attempt != "" {
		h.finishAttempt(w, r, attempt, code)
		return
	}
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

// finishAttempt signs the app's attempt in. The browser that ran the sign-in
// gets no session of its own.
func (h *googleLoginHandler) finishAttempt(w http.ResponseWriter, r *http.Request, attempt, code string) {
	w.Header().Set("Cache-Control", "no-store")
	if code == "" {
		h.attempts.finish(attempt, service.LoginResult{})
		http.Error(w, "Google sign-in was cancelled or failed.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := h.service.CompleteGoogleLogin(ctx, code, localClientIP(r), r.UserAgent())
	if err != nil {
		h.attempts.finish(attempt, service.LoginResult{})
		http.Error(w, "Google sign-in failed. Check that this Google account is invited to this server.", http.StatusUnauthorized)
		return
	}
	h.attempts.finish(attempt, result)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Google sign-in complete. You can close this tab and return to Remote."))
}
