package transport

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

// localLoginAttempt counts one key's failures until ResetAt.
type localLoginAttempt struct {
	Failures int
	ResetAt  time.Time
}

// localLoginLimiter refuses a key after five failures within
// auth.LoginFailureWindow. Keys combine the client address and the route.
type localLoginLimiter struct {
	mu       sync.Mutex
	attempts map[string]localLoginAttempt
}

// newLocalLoginLimiter returns a limiter with no failures recorded.
func newLocalLoginLimiter() *localLoginLimiter {
	return &localLoginLimiter{attempts: make(map[string]localLoginAttempt)}
}

// Allow reports whether key may try again: it has fewer than five failures
// or its window has passed.
func (l *localLoginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	attempt, ok := l.attempts[key]
	if !ok || time.Now().After(attempt.ResetAt) {
		delete(l.attempts, key)
		return true
	}
	return attempt.Failures < 5
}

// Failure records a failure for key, starting a new window when the last one
// passed.
func (l *localLoginLimiter) Failure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	attempt := l.attempts[key]
	if attempt.ResetAt.Before(now) {
		attempt = localLoginAttempt{ResetAt: now.Add(auth.LoginFailureWindow)}
	}
	attempt.Failures++
	l.attempts[key] = attempt
}

// Success forgets key's failures.
func (l *localLoginLimiter) Success(key string) {
	l.mu.Lock()
	delete(l.attempts, key)
	l.mu.Unlock()
}

// localClientIP returns the client address our own reverse proxy observed.
// Caddy fronts the backend on loopback and appends the peer address to any
// X-Forwarded-For the caller supplied, so the rightmost entry is the last hop
// we vouch for; every entry left of it is caller-controlled and must never key
// a rate limiter. Falls back to the peer address for direct (unproxied) access.
func localClientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		hops := strings.Split(forwarded, ",")
		if ip := strings.TrimSpace(hops[len(hops)-1]); ip != "" {
			return ip
		}
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

// localLoginRateLimitKey returns the limiter key for password sign-ins from
// the request's client address.
func localLoginRateLimitKey(r *http.Request) string {
	return localClientIP(r) + "|login"
}
