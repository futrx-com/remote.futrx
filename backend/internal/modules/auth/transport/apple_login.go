package transport

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"html/template"
	"net/http"
	"strings"
	"sync"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

// appleLoginHandler serves Apple sign-in requests.
type appleLoginHandler struct {
	service      *service.Service
	provider     *service.AppleAuthenticator
	attempts     appleAttempts
	confirmation *template.Template
}

// appleAttempt holds the state of a single sign-in attempt.
type appleAttempt struct {
	secret   string
	code     string
	failures int
	expires  time.Time
	started  bool
	finished bool
	result   service.LoginResult
}

// appleAttempts protects active sign-in attempts.
type appleAttempts struct {
	mu      sync.Mutex
	entries map[string]appleAttempt
}

// registerRoutes mounts the Apple sign-in endpoints.
func (h *appleLoginHandler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/start", h.startAttempt)
	mux.HandleFunc("POST /auth/apple/poll", h.pollAttempt)
	mux.HandleFunc("POST "+auth.AppleCallbackPath, h.callback)
}

// login confirms the app code and redirects to Apple.
func (h *appleLoginHandler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	attempt := r.URL.Query().Get("attempt")
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 2048)
		if r.ParseForm() != nil {
			http.Error(w, "Invalid Apple sign-in request.", http.StatusBadRequest)
			return
		}
		attempt = r.PostForm.Get("attempt")
		if !h.beginAttempt(attempt, r.PostForm.Get("code")) {
			http.Error(w, "Incorrect or expired sign-in code. Return to Remote and try again.", http.StatusBadRequest)
			return
		}
	} else {
		if attempt == "" {
			http.Error(w, "Start Apple sign-in in the Remote app.", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = h.confirmation.Execute(w, attempt)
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
		h.finishAttempt(attempt, service.LoginResult{})
		http.Error(w, "Apple sign-in was cancelled or failed.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	result, err := h.provider.CompleteLogin(ctx, h.service, code, nonce, localClientIP(r), r.UserAgent())
	if err != nil {
		h.finishAttempt(attempt, service.LoginResult{})
		http.Error(w, "Apple sign-in failed. Check that the Apple email address is invited to this server.", http.StatusUnauthorized)
		return
	}
	h.finishAttempt(attempt, result)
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

// newAppleConfirmation parses the browser confirmation form.
func newAppleConfirmation() *template.Template {
	return template.Must(template.New("apple-confirmation").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect Apple sign-in to Remote</title>
<h1>Connect Apple sign-in to Remote</h1>
<p>Enter the code displayed in the Remote app where you started sign-in.</p>
<form action="/auth/apple/login" method="post">
<input type="hidden" name="attempt" value="{{.}}">
<label>Code <input name="code" maxlength="8" required autocomplete="off" autocapitalize="characters"></label>
<button>Continue to Apple</button>
</form></html>`))
}

// startAttempt creates a sign-in attempt for the app.
func (h *appleLoginHandler) startAttempt(w http.ResponseWriter, r *http.Request) {
	h.attempts.mu.Lock()
	defer h.attempts.mu.Unlock()
	now := time.Now()
	for id, attempt := range h.attempts.entries {
		if now.After(attempt.expires) {
			delete(h.attempts.entries, id)
		}
	}
	if len(h.attempts.entries) >= 512 {
		coretransport.SendErr(w, http.StatusTooManyRequests, "Too many sign-in attempts. Try again shortly.")
		return
	}
	if h.attempts.entries == nil {
		h.attempts.entries = make(map[string]appleAttempt)
	}
	id, secret, code := rand.Text(), rand.Text(), rand.Text()[:8]
	h.attempts.entries[id] = appleAttempt{secret: secret, code: code, expires: now.Add(auth.AppleAttemptTTL)}
	w.Header().Set("Cache-Control", "no-store")
	coretransport.SendJSON(w, http.StatusOK, map[string]string{"id": id, "secret": secret, "code": code})
}

// beginAttempt checks the confirmation code and marks the attempt started.
func (h *appleLoginHandler) beginAttempt(id, code string) bool {
	h.attempts.mu.Lock()
	defer h.attempts.mu.Unlock()
	attempt, ok := h.attempts.entries[id]
	if !ok || attempt.started || time.Now().After(attempt.expires) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(attempt.code), []byte(strings.ToUpper(strings.TrimSpace(code)))) != 1 {
		attempt.failures++
		if attempt.failures >= 5 {
			delete(h.attempts.entries, id)
		} else {
			h.attempts.entries[id] = attempt
		}
		return false
	}
	attempt.started = true
	h.attempts.entries[id] = attempt
	return true
}

// finishAttempt stores the result for the app to collect.
func (h *appleLoginHandler) finishAttempt(id string, result service.LoginResult) {
	h.attempts.mu.Lock()
	defer h.attempts.mu.Unlock()
	if attempt, ok := h.attempts.entries[id]; ok {
		attempt.finished = true
		attempt.result = result
		h.attempts.entries[id] = attempt
	}
}

// pollAttempt returns the result to the app that started the attempt.
func (h *appleLoginHandler) pollAttempt(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var input struct{ ID, Secret string }
	if err := readJSONBody(r, &input); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "Invalid Apple sign-in request.")
		return
	}
	h.attempts.mu.Lock()
	defer h.attempts.mu.Unlock()
	attempt, ok := h.attempts.entries[input.ID]
	if !ok || time.Now().After(attempt.expires) ||
		subtle.ConstantTimeCompare([]byte(attempt.secret), []byte(input.Secret)) != 1 {
		coretransport.SendErr(w, http.StatusUnauthorized, "Apple sign-in expired. Start again.")
		return
	}
	if !attempt.finished {
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"pending": true})
		return
	}
	delete(h.attempts.entries, input.ID)
	if attempt.result.PendingToken != "" {
		setPendingCookie(w, h.service, attempt.result.PendingToken)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"twoFactorRequired": true})
		return
	}
	if attempt.result.Completed {
		setSessionCookie(w, h.service, attempt.result.CookieValue)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
		return
	}
	coretransport.SendErr(w, http.StatusUnauthorized, "Apple sign-in was cancelled or the account could not sign in.")
}

// appleCookieState splits the cookie into its three fields.
func appleCookieState(value string) (state, nonce, attempt string) {
	state, rest, _ := strings.Cut(value, ".")
	nonce, attempt, _ = strings.Cut(rest, ".")
	return
}
