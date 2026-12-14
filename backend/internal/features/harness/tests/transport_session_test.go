package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// transportSessionToken reads the auth session cookie, as the wiring's
// session token does.
func transportSessionToken(r *http.Request) string {
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// transportSessionCookie returns the auth session cookie carrying token.
func transportSessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: auth.SessionCookieName, Value: token}
}

// transportSignIn issues a password session for email and returns its
// cookie.
func transportSignIn(t *testing.T, authService *authservice.Service, email string) *http.Cookie {
	t.Helper()
	token, err := authService.IssueSession(
		context.Background(), authservice.User{Email: email}, auth.SignInMethodPassword, "", "",
	)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	return transportSessionCookie(token)
}
