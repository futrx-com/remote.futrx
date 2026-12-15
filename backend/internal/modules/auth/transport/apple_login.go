package transport

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"html/template"
	"net/http"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

const appleStateCookie = "__Secure-remote_apple_state"
const appleCallbackPath = "/auth/apple/callback"

type appleLoginHandler struct {
	service  *service.Service
	provider *service.AppleAuthenticator
	attempts appleAttempts
}

func (h *appleLoginHandler) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/login", h.login)
	mux.HandleFunc("POST /auth/apple/start", h.startAttempt)
	mux.HandleFunc("POST /auth/apple/poll", h.pollAttempt)
	mux.HandleFunc("POST "+appleCallbackPath, h.callback)
}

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
		_ = appleConfirmation.Execute(w, attempt)
		return
	}
	state, nonce := rand.Text(), rand.Text()
	http.SetCookie(w, appleCookie(state+"."+nonce+"."+attempt, 600))
	http.Redirect(w, r, h.provider.AuthorizationURL(state, nonce), http.StatusFound)
}

func (h *appleLoginHandler) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	cookie, err := r.Cookie(appleStateCookie)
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

func appleCookie(value string, age int) *http.Cookie {
	return &http.Cookie{
		Name: appleStateCookie, Value: value, Path: appleCallbackPath, MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteNoneMode,
	}
}

var appleConfirmation = template.Must(template.New("apple-confirmation").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect Apple sign-in to Remote</title>
<h1>Connect Apple sign-in to Remote</h1>
<p>Enter the code displayed in the Remote app where you started sign-in.</p>
<form action="/auth/apple/login" method="post">
<input type="hidden" name="attempt" value="{{.}}">
<label>Code <input name="code" maxlength="8" required autocomplete="off" autocapitalize="characters"></label>
<button>Continue to Apple</button>
</form></html>`))
