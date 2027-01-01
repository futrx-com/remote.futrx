package transport

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/previewaccess/service"
)

// Handler serves /auth/verify, the forward-auth check Caddy makes before
// every request to a project's dev URLs. It reads the forwarded request and
// asks the service, which decides who may through.
type Handler struct {
	service *service.Service
	config  Config
}

// Config says how the handler reads the browser session.
type Config struct {
	// SessionToken returns the token of the browser session a request
	// carries, from the auth module's session cookie, or "" when it carries
	// none. Without it, every request is anonymous.
	SessionToken func(*http.Request) string
}

// New returns a Handler for svc.
func New(svc *service.Service, config Config) *Handler {
	return &Handler{service: svc, config: config}
}

// RegisterRoutes mounts the forward-auth check on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(previewaccess.VerifyRoute, h.verify)
}

// verify answers 200 to let the request through, a redirect to exchange a
// share token or to sign in, or the refusal's status.
func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Host")))
	slug, port := h.service.MatchPreviewHost(host)

	// Only the preview host class can be authorized by a public share link.
	// It runs before the session check so that a member who opens a share
	// URL themselves also gets the token stripped from it rather than
	// forwarding it into the project's own request logs.
	if h.service.CanShare(slug, port) && h.authorizeShare(w, r, slug, port) {
		return
	}
	if h.verifySession(w, r, slug, port) {
		w.WriteHeader(http.StatusOK)
	}
}

// authorizeShare is the public-link gate for preview hosts. It reports whether
// it produced a response; when it returns false the caller falls back to the
// ordinary platform-session check.
//
// Two shapes of request arrive here:
//
//  1. First visit, carrying ?share=<token>. The token is validated for exactly
//     this slug and port, then exchanged for a cookie and a redirect to the
//     same URL without the token.
//  2. Every later request, carrying the cookie. The signed pass is checked
//     against this slug and port, and the link is re-read from the store so a
//     revoked link stops working on the next request.
//
// The exchange has to be a redirect rather than a plain 200: Caddy's
// forward_auth discards the auth response on 2xx and forwards only the
// original request, so a Set-Cookie header on a 200 would never reach the
// browser. A 3xx is relayed whole. Dropping the token from the URL also keeps
// it out of the visitor's history, the Referer header, and the project's own
// access logs.
func (h *Handler) authorizeShare(w http.ResponseWriter, r *http.Request, slug string, port int) bool {
	if original := forwardedURI(r); original != nil {
		if token, clean := h.service.SplitShareToken(*original); token != "" {
			grant, ok := h.service.AcceptShareToken(r.Context(), slug, port, token)
			if !ok {
				return false
			}
			landing := shareLandingURL(r, clean, h.service.BaseURL())
			if landing == "" {
				return false
			}
			startShareSession(w, r, grant, landing)
			return true
		}
	}
	if !h.service.AllowsSharePass(r.Context(), shareCookieValue(r), slug, port) {
		return false
	}
	w.WriteHeader(http.StatusOK)
	return true
}

// verifySession checks the request's session for slug's port and answers a
// refusal: a redirect to sign in, 404 for an unknown project, 403 for a
// caller the project or the workspace policy refuses, and 500 otherwise.
func (h *Handler) verifySession(w http.ResponseWriter, r *http.Request, slug string, port int) bool {
	err := h.service.AuthorizeSession(r.Context(), h.sessionToken(r), slug, port)
	if err == nil {
		return true
	}

	switch {
	case errors.Is(err, previewaccess.ErrAuthenticationRequired):
		h.redirectToLogin(w, r)
	case errors.Is(err, previewaccess.ErrProjectNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, previewaccess.ErrWorkspaceDenied), errors.Is(err, previewaccess.ErrProjectAccessDenied),
		errors.Is(err, previewaccess.ErrApplicationDenied), errors.Is(err, previewaccess.ErrAccountNotAuthorized):
		http.Error(w, err.Error(), http.StatusForbidden)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
	return false
}

// redirectToLogin sends the browser to the platform's sign-in page, returning
// it to the original URL afterwards when that URL is on the platform's own
// domains.
func (h *Handler) redirectToLogin(w http.ResponseWriter, r *http.Request) {
	base := h.service.BaseURL()
	if base == "" {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	loginURL := base + "/"
	if returnTo := reconstructOriginalURL(r); returnTo != "" && coretransport.IsSafeReturnTo(returnTo, base) {
		loginURL += "?return_to=" + url.QueryEscape(returnTo)
	}
	http.Redirect(w, r, loginURL, http.StatusFound)
}

// startShareSession sets the share cookie for grant and redirects to landing.
func startShareSession(w http.ResponseWriter, r *http.Request, grant service.Grant, landing string) {
	http.SetCookie(w, &http.Cookie{
		Name:  previewaccess.ShareCookieName,
		Value: grant.Pass,
		// No Domain: the browser scopes the cookie to this exact preview
		// hostname, so it never reaches the base domain, application web routes, or a
		// different project's preview.
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
		Expires:  grant.ExpiresAt,
		MaxAge:   int(time.Until(grant.ExpiresAt).Seconds()),
	})
	http.Redirect(w, r, landing, http.StatusFound)
}

// shareLandingURL rebuilds the visitor's original URL from clean, the
// forwarded URI with the token removed. It returns "" when the result would
// leave the platform's own domains, which the preview host pattern already
// rules out but is cheap to re-check.
func shareLandingURL(r *http.Request, clean url.URL, base string) string {
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
	}
	if clean.Path == "" {
		clean.Path = "/"
	}
	landing := proto + "://" + r.Header.Get("X-Forwarded-Host") + clean.RequestURI()
	if !coretransport.IsSafeReturnTo(landing, base) {
		return ""
	}
	return landing
}

// forwardedURI parses the original request URI Caddy forwards, or returns nil
// when there is none or it does not parse.
func forwardedURI(r *http.Request) *url.URL {
	raw := r.Header.Get("X-Forwarded-Uri")
	if raw == "" {
		return nil
	}
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return nil
	}
	return parsed
}

// reconstructOriginalURL rebuilds the URL the browser asked for from the
// forwarded headers, or returns "" when the host or URI is missing.
func reconstructOriginalURL(r *http.Request) string {
	host := r.Header.Get("X-Forwarded-Host")
	uri := r.Header.Get("X-Forwarded-Uri")
	if host == "" || uri == "" {
		return ""
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
	}
	return proto + "://" + host + uri
}

// shareCookieValue returns the share cookie the request carries, or "".
func shareCookieValue(r *http.Request) string {
	cookie, err := r.Cookie(previewaccess.ShareCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// sessionToken returns the token of the session r carries, or "".
func (h *Handler) sessionToken(r *http.Request) string {
	if h.config.SessionToken == nil {
		return ""
	}
	return h.config.SessionToken(r)
}
