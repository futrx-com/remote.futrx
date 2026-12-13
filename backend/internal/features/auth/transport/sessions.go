package transport

import (
	"context"
	"errors"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// Sessions resolves the browser session a request carries through the auth
// service. The server's auth middleware reads who is calling through it,
// and so do the auth routes that act on the caller's own session.
type Sessions struct {
	service *service.Service
}

// NewSessions returns Sessions over svc.
func NewSessions(svc *service.Service) *Sessions {
	return &Sessions{service: svc}
}

// Session returns the email and subject of the session r carries, or an
// error when it carries none or there is no auth service.
func (s *Sessions) Session(r *http.Request) (string, string, error) {
	session, err := s.current(r)
	if err != nil {
		return "", "", err
	}
	return session.Email, session.Sub, nil
}

// IsAdmin reports whether email is an administrator.
func (s *Sessions) IsAdmin(ctx context.Context, email string) (bool, error) {
	return s.service.IsAdmin(ctx, email)
}

// IsRegistered reports whether email belongs to a registered user.
func (s *Sessions) IsRegistered(ctx context.Context, email string) (bool, error) {
	return s.service.IsRegistered(ctx, email)
}

// current returns the session r carries.
func (s *Sessions) current(r *http.Request) (*service.Session, error) {
	if s == nil || s.service == nil {
		return nil, errors.New("no auth service")
	}
	return s.service.CurrentSession(r.Context(), SessionToken(r))
}

// SessionToken returns the value of the session cookie r carries, or "".
func SessionToken(r *http.Request) string {
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
