package httphandlers

import (
	"errors"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

var projectVerifyHostPattern = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)--(\d{4,5})\.dev\.(.+)$`)

type authVerifyHandler struct {
	auth   *authservice.Service
	access *authservice.AccessVerifier
	shares shareAuthorizer
}

// NewAuthVerifyHandler returns the edge proxy's forward-auth check at
// /auth/verify. It verifies sessions and project access through auth, and
// public preview links once WithShares provides the share service.
func NewAuthVerifyHandler(auth *authservice.Service, access *authservice.AccessVerifier) *authVerifyHandler {
	return &authVerifyHandler{auth: auth, access: access}
}

// WithShares lets public preview links authorize <slug>--<port>.dev.<host>
// requests at /auth/verify. Without it the edge stays session-only.
func (h *authVerifyHandler) WithShares(shares *projectshareservice.Service) *authVerifyHandler {
	if shares != nil {
		h.shares = shares
	}
	return h
}

func (h *authVerifyHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/auth/verify", h.verify)
}

func (h *authVerifyHandler) verify(w http.ResponseWriter, r *http.Request) {
	host := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Host")))
	matchedSlug, matchedPort := h.matchPreviewHost(host)

	// Only the preview host class can be authorized by a public share link.
	// It runs before the session check so that a member who opens a share
	// URL themselves also gets the token stripped from it rather than
	// forwarding it into the project's own request logs.
	if matchedSlug != "" && previewCapability(matchedPort) == "" && h.authorizeShare(w, r, matchedSlug, matchedPort) {
		return
	}
	if h.verifySession(w, r, matchedSlug) {
		w.WriteHeader(http.StatusOK)
	}
}

func (h *authVerifyHandler) verifySession(w http.ResponseWriter, r *http.Request, matchedSlug string) bool {
	var err error
	_, port := h.matchPreviewHost(strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))))
	if capability := previewCapability(port); capability != "" {
		err = h.access.VerifyWorkspace(r.Context(), httptransport.SessionCookieValue(r), matchedSlug, capability)
	} else {
		err = h.access.Verify(r.Context(), httptransport.SessionCookieValue(r), matchedSlug)
	}
	if err == nil {
		return true
	}

	switch {
	case errors.Is(err, authfeature.ErrAuthenticationRequired):
		h.redirectToLogin(w, r)
	case errors.Is(err, authfeature.ErrProjectNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, rbac.ErrDenied), errors.Is(err, rbac.ErrActorRequired), errors.Is(err, authfeature.ErrProjectAccessDenied),
		errors.Is(err, authfeature.ErrAccountNotAuthorized):
		http.Error(w, err.Error(), http.StatusForbidden)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
	return false
}

// matchPreviewHost resolves a forwarded host to the project slug and port
// behind a <slug>--<port>.dev.<base> preview URL. Anything else yields an
// empty slug, which keeps the caller on the session-only path.
func (h *authVerifyHandler) matchPreviewHost(host string) (string, int) {
	match := projectVerifyHostPattern.FindStringSubmatch(host)
	if match == nil {
		return "", 0
	}
	base := strings.ToLower(strings.TrimSpace(baseHost(h.auth.BaseURL())))
	if base == "" || match[3] != base {
		return "", 0
	}
	port, err := strconv.Atoi(match[2])
	if err != nil {
		return match[1], 0
	}
	return match[1], port
}

func (h *authVerifyHandler) redirectToLogin(w http.ResponseWriter, r *http.Request) {
	base := h.auth.BaseURL()
	if base == "" {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	loginURL := base + "/"
	if returnTo := reconstructOriginalURL(r); returnTo != "" && isSafeReturnTo(returnTo, base) {
		loginURL += "?return_to=" + url.QueryEscape(returnTo)
	}
	http.Redirect(w, r, loginURL, http.StatusFound)
}

func previewCapability(port int) string {
	switch port {
	case 8842:
		return "ide"
	case 8843:
		return "terminal"
	case 8844:
		return "files"
	case 9222:
		return "browser"
	}
	return ""
}
