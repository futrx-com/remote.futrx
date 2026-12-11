package httphandlers

import (
	"errors"
	"net/http"
	"strings"

	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// callerEmailFromRequest returns the lower-cased email of the session the
// request carries. The harness handlers here have not moved into a feature,
// so they read the session through the auth service themselves.
func callerEmailFromRequest(r *http.Request, auth *authservice.Service) (string, error) {
	if auth == nil {
		return "", errors.New("no auth service")
	}
	session, err := auth.CurrentSession(r.Context(), sessionCookie(r))
	if err != nil || session == nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(session.Email)), nil
}

// sessionCookie returns the value of the auth session cookie r carries, or "".
func sessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(authfeature.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
