package transport

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

// appleLoginHandler serves Apple sign-in requests.
type appleLoginHandler struct {
	service  *service.Service
	provider *service.AppleAuthenticator
	attempts *browserSignIn
}

// registerRoutes mounts the Apple sign-in endpoints.
func (h *appleLoginHandler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/start", h.attempts.start)
	mux.HandleFunc("POST /auth/apple/poll", h.attempts.poll)
	mux.HandleFunc("POST "+auth.AppleCallbackPath, h.callback)
}

// login confirms the app code and redirects to Apple.
func (h *appleLoginHandler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		attempt := r.URL.Query().Get("attempt")
		if attempt == "" {
			http.Error(w, "Start Apple sign-in in the Remote app.", http.StatusBadRequest)
			return
		}
		h.attempts.confirm(w, attempt)
		return
	}
	attempt, ok := h.attempts.submitted(w, r)
	if !ok {
		return
	}
	state, nonce := rand.Text(), rand.Text()
	http.SetCookie(w, appleCookie(state+"."+nonce+"."+attempt, 600))
	http.Redirect(w, r, h.provider.AuthorizationURL(state, nonce), http.StatusFound)
}

// callback handles the Apple authorization response.
func (h *appleLoginHandler) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	cookie, err := r.Cookie(auth.AppleStateCookie)
	if err != nil || r.ParseForm() != nil {
		http.Error(w, "Apple sign-in expired. Start again.", http.StatusBadRequest)
		return
	}
	state, nonce, attempt := appleCookieState(cookie.Value)
	if state == "" || nonce == "" || attempt == "" || subtle.ConstantTimeCompare([]byte(state), []byte(r.PostForm.Get("state"))) != 1 {
		http.Error(w, "Apple sign-in expired. Start again.", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, appleCookie("", -1))
	code := r.PostForm.Get("code")
	if code == "" {
		h.attempts.finish(attempt, service.LoginResult{})
		http.Error(w, "Apple sign-in was cancelled or failed.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := h.provider.CompleteLogin(ctx, h.service, code, nonce, localClientIP(r), r.UserAgent())
	if err != nil {
		h.attempts.finish(attempt, service.LoginResult{})
		http.Error(w, "Apple sign-in failed. Check that the Apple email address is invited to this server.", http.StatusUnauthorized)
		return
	}
	h.attempts.finish(attempt, result)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Apple sign-in complete. You can close this tab and return to Remote."))
}

// appleCookie builds the state cookie scoped to the callback.
func appleCookie(value string, age int) *http.Cookie {
	return &http.Cookie{
		Name: auth.AppleStateCookie, Value: value, Path: auth.AppleCallbackPath, MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode,
	}
}

// appleCookieState splits the cookie into its three fields.
func appleCookieState(value string) (state, nonce, attempt string) {
	state, rest, _ := strings.Cut(value, ".")
	nonce, attempt, _ = strings.Cut(rest, ".")
	return
}
