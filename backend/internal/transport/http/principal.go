package httptransport

import (
	"context"
	"errors"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"net/http"
	"net/url"
	"strings"
)

// PrincipalResolver centralizes the translation from an HTTP request to the
// authenticated application principal used by handlers and access gates.
type PrincipalResolver struct {
	auth *authservice.Service
}

func NewPrincipalResolver(auth *authservice.Service) *PrincipalResolver {
	return &PrincipalResolver{auth: auth}
}

func (r *PrincipalResolver) Session(request *http.Request) (*authservice.Session, error) {
	if r == nil || r.auth == nil {
		return nil, errors.New("no auth service")
	}
	return r.auth.CurrentSession(request.Context(), SessionCookieValue(request))
}

func (r *PrincipalResolver) Email(request *http.Request) (string, error) {
	session, err := r.Session(request)
	if err != nil || session == nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(session.Email)), nil
}

func (r *PrincipalResolver) EmailAndAdmin(ctx context.Context, request *http.Request) (string, bool, error) {
	email, err := r.Email(request)
	if err != nil || email == "" {
		return "", false, err
	}
	isAdmin, err := r.auth.IsAdmin(ctx, email)
	if err != nil {
		return email, false, err
	}
	return email, isAdmin, nil
}

func SessionCookieValue(request *http.Request) string {
	cookie, err := request.Cookie(authfeature.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// IsSafeReturnTo permits the configured origin and its subdomains only.
func IsSafeReturnTo(rawURL, base string) bool {
	if rawURL == "" || len(rawURL) > 2048 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	bu, err := url.Parse(base)
	if err != nil || bu.Host == "" {
		return false
	}
	return u.Host == bu.Host || strings.HasSuffix(u.Host, "."+bu.Host)
}
