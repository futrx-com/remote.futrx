package tests

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The rate limiter that guards /auth/local/claim and /auth/local/login keys on
// the client address. Caddy fronts the backend on loopback and *appends* the
// peer address to any X-Forwarded-For the client supplied, so the rightmost
// entry is the only one our own proxy vouches for. Reading the leftmost entry
// instead hands the limiter's key to the caller: rotate the header, get a fresh
// bucket every request, and the limit never fires.
//
// Each test spends an address's five allowed failures, then sends a sixth
// request shaped differently but naming the same address: it must be refused.

// failLogin sends one wrong-password sign-in from remoteAddr with forwarded as
// its X-Forwarded-For (none when empty) and returns the status.
func failLogin(t *testing.T, mux *http.ServeMux, remoteAddr, forwarded string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/local/login",
		strings.NewReader(`{"email":"owner@example.com","password":"not the password"}`))
	req.RemoteAddr = remoteAddr
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec.Code
}

// spendLoginFailures uses up the five failures allowed for one address.
func spendLoginFailures(t *testing.T, mux *http.ServeMux, remoteAddr, forwarded string) {
	t.Helper()
	for i := range 5 {
		if code := failLogin(t, mux, remoteAddr, forwarded); code != http.StatusUnauthorized {
			t.Fatalf("failure %d = %d, want 401 before the limit", i+1, code)
		}
	}
}

func TestLocalClientIPIgnoresSpoofedForwardedPrefix(t *testing.T) {
	mux, _ := newTwoFactorTestMux(t)
	spendLoginFailures(t, mux, "127.0.0.1:41234", "1.2.3.4, 203.0.113.9")
	if code := failLogin(t, mux, "127.0.0.1:41234", "203.0.113.9"); code != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt from the proxy-appended 203.0.113.9 = %d, want 429", code)
	}
}

func TestLocalClientIPUsesSingleForwardedEntry(t *testing.T) {
	mux, _ := newTwoFactorTestMux(t)
	spendLoginFailures(t, mux, "127.0.0.1:41234", "203.0.113.9")
	if code := failLogin(t, mux, "203.0.113.9:41234", ""); code != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt from 203.0.113.9 = %d, want 429", code)
	}
}

// Direct access (no proxy in front) has no X-Forwarded-For at all, so the peer
// address is the only thing to key on.
func TestLocalClientIPFallsBackToRemoteAddr(t *testing.T) {
	mux, _ := newTwoFactorTestMux(t)
	spendLoginFailures(t, mux, "198.51.100.7:52000", "")
	if code := failLogin(t, mux, "127.0.0.1:41234", "198.51.100.7"); code != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt from 198.51.100.7 = %d, want 429", code)
	}
}

// A caller behind one real proxy cannot escape its own bucket by prepending
// junk: every request still keys on the address Caddy observed, so the sixth
// failure is refused like any other.
func TestClaimRateLimitNotBypassableViaForwardedHeader(t *testing.T) {
	mux, _ := newTwoFactorTestMux(t)
	attempt := func(spoofed string) int {
		req := httptest.NewRequest(http.MethodPost, "/auth/local/claim",
			strings.NewReader(`{"email":"owner@example.com","password":"correct horse battery","setupToken":"wrong"}`))
		req.RemoteAddr = "127.0.0.1:41234"
		req.Header.Set("X-Forwarded-For", spoofed+", 203.0.113.9")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	for i := range 5 {
		if code := attempt(fmt.Sprintf("10.0.0.%d", i)); code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d refused before the limit was reached", i+1)
		}
	}
	if code := attempt("10.0.0.99"); code != http.StatusTooManyRequests {
		t.Fatalf("a rotated X-Forwarded-For prefix bypassed the claim rate limit: %d", code)
	}
}
