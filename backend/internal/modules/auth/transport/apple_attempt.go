package transport

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
)

const appleAttemptTTL = 10 * time.Minute

type appleAttempt struct {
	secret   string
	code     string
	failures int
	expires  time.Time
	started  bool
	finished bool
	result   service.LoginResult
}

type appleAttempts struct {
	mu      sync.Mutex
	entries map[string]appleAttempt
}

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
	h.attempts.entries[id] = appleAttempt{secret: secret, code: code, expires: now.Add(appleAttemptTTL)}
	w.Header().Set("Cache-Control", "no-store")
	coretransport.SendJSON(w, http.StatusOK, map[string]string{"id": id, "secret": secret, "code": code})
}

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

func (h *appleLoginHandler) finishAttempt(id string, result service.LoginResult) {
	h.attempts.mu.Lock()
	defer h.attempts.mu.Unlock()
	if attempt, ok := h.attempts.entries[id]; ok {
		attempt.finished = true
		attempt.result = result
		h.attempts.entries[id] = attempt
	}
}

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

func appleCookieState(value string) (state, nonce, attempt string) {
	state, rest, _ := strings.Cut(value, ".")
	nonce, attempt, _ = strings.Cut(rest, ".")
	return
}
