package transport

import (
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

// browserSignIn lets an app sign in through another browser, for providers
// that refuse to run inside the app. The app starts an attempt, the person
// types its code in the browser and signs in there, and the app polls with its
// secret for the session.
type browserSignIn struct {
	service *service.Service
	// provider and loginPath name the flow on the confirmation page.
	provider     string
	loginPath    string
	confirmation *template.Template

	mu      sync.Mutex
	entries map[string]signInAttempt
}

// signInAttempt holds the state of a single sign-in attempt.
type signInAttempt struct {
	secret   string
	code     string
	failures int
	expires  time.Time
	started  bool
	finished bool
	result   service.LoginResult
}

// newBrowserSignIn returns the attempts of one provider, whose confirmation
// form posts to loginPath.
func newBrowserSignIn(svc *service.Service, provider, loginPath string) *browserSignIn {
	// The form asks for the code the app shows, so that opening a link is not
	// enough to sign someone else's app in.
	confirmation := template.Must(template.New("sign-in-confirmation").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>Connect {{.Provider}} sign-in to Remote</title>
<h1>Connect {{.Provider}} sign-in to Remote</h1>
<p>Enter the code displayed in the Remote app where you started sign-in.</p>
<form action="{{.Action}}" method="post">
<input type="hidden" name="attempt" value="{{.Attempt}}">
<label>Code <input name="code" maxlength="8" required autocomplete="off" autocapitalize="characters"></label>
<button>Continue to {{.Provider}}</button>
</form></html>`))
	return &browserSignIn{service: svc, provider: provider, loginPath: loginPath, confirmation: confirmation}
}

// confirm serves the page that asks for the code of attempt.
func (b *browserSignIn) confirm(w http.ResponseWriter, attempt string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = b.confirmation.Execute(w, struct{ Provider, Action, Attempt string }{b.provider, b.loginPath, attempt})
}

// submitted reads the confirmation form and marks its attempt started. It
// answers the request itself and returns false when the code does not match.
func (b *browserSignIn) submitted(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if r.ParseForm() != nil {
		http.Error(w, "Invalid "+b.provider+" sign-in request.", http.StatusBadRequest)
		return "", false
	}
	attempt := r.PostForm.Get("attempt")
	if !b.begin(attempt, r.PostForm.Get("code")) {
		http.Error(w, "Incorrect or expired sign-in code. Return to Remote and try again.", http.StatusBadRequest)
		return "", false
	}
	return attempt, true
}

// start creates a sign-in attempt for the app.
func (b *browserSignIn) start(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	for id, attempt := range b.entries {
		if now.After(attempt.expires) {
			delete(b.entries, id)
		}
	}
	if len(b.entries) >= 512 {
		coretransport.SendErr(w, http.StatusTooManyRequests, "Too many sign-in attempts. Try again shortly.")
		return
	}
	if b.entries == nil {
		b.entries = make(map[string]signInAttempt)
	}
	id, secret, code := rand.Text(), rand.Text(), rand.Text()[:8]
	b.entries[id] = signInAttempt{secret: secret, code: code, expires: now.Add(auth.SignInAttemptTTL)}
	w.Header().Set("Cache-Control", "no-store")
	coretransport.SendJSON(w, http.StatusOK, map[string]string{"id": id, "secret": secret, "code": code})
}

// begin checks the confirmation code and marks the attempt started. Five
// wrong codes discard the attempt.
func (b *browserSignIn) begin(id, code string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	attempt, ok := b.entries[id]
	if !ok || attempt.started || time.Now().After(attempt.expires) {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(attempt.code), []byte(strings.ToUpper(strings.TrimSpace(code)))) != 1 {
		attempt.failures++
		if attempt.failures >= 5 {
			delete(b.entries, id)
		} else {
			b.entries[id] = attempt
		}
		return false
	}
	attempt.started = true
	b.entries[id] = attempt
	return true
}

// finish stores the result for the app to collect. A zero result fails the
// attempt.
func (b *browserSignIn) finish(id string, result service.LoginResult) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if attempt, ok := b.entries[id]; ok {
		attempt.finished = true
		attempt.result = result
		b.entries[id] = attempt
	}
}

// poll returns the result to the app that started the attempt.
func (b *browserSignIn) poll(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	var input struct{ ID, Secret string }
	if err := readJSONBody(r, &input); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "Invalid "+b.provider+" sign-in request.")
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	attempt, ok := b.entries[input.ID]
	if !ok || time.Now().After(attempt.expires) ||
		subtle.ConstantTimeCompare([]byte(attempt.secret), []byte(input.Secret)) != 1 {
		coretransport.SendErr(w, http.StatusUnauthorized, b.provider+" sign-in expired. Start again.")
		return
	}
	if !attempt.finished {
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"pending": true})
		return
	}
	delete(b.entries, input.ID)
	if attempt.result.PendingToken != "" {
		setPendingCookie(w, b.service, attempt.result.PendingToken)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"twoFactorRequired": true})
		return
	}
	if attempt.result.Completed {
		setSessionCookie(w, b.service, attempt.result.CookieValue)
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"authenticated": true})
		return
	}
	coretransport.SendErr(w, http.StatusUnauthorized, b.provider+" sign-in was cancelled or the account could not sign in.")
}
