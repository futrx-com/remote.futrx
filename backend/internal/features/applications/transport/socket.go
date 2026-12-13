package transport

import (
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// socketRelay relays a browser WebSocket to the service of a project
// application that declares `socket` in its manifest. Backend routes carry no
// WebSocket; this is the route that does.
type socketRelay struct {
	service *service.Service
	web     *webGateway
}

// serve relays a WebSocket from the signed-in browser to the service of a
// project application that declared a socket. It runs on Remote's own origin,
// so the browser's same-origin checks apply, and the caller must be a project
// member (the project handler checked that and that the instance belongs to
// the project) with access to the application. The upstream is always the
// project's own container on the declared port.
func (s *socketRelay) serve(w http.ResponseWriter, r *http.Request, instanceID, projectID, path string) {
	if !isWebSocketUpgrade(r) {
		coretransport.SendErr(w, http.StatusBadRequest, "a WebSocket upgrade is required")
		return
	}
	target, ok, err := s.service.ProjectSocketTarget(r.Context(), instanceID)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, "application unavailable")
		return
	}
	if !ok || target.ProjectID != projectID {
		coretransport.SendErr(w, http.StatusNotFound, "socket unavailable")
		return
	}
	slug, ok := s.callerProjectSlug(w, r, projectID)
	if !ok {
		return
	}
	if err := s.service.AuthorizeWeb(r.Context(), instanceID); err != nil {
		sendAccessError(w, err)
		return
	}
	upstream := &url.URL{Scheme: "http", Host: net.JoinHostPort(slug+".lxd", strconv.Itoa(target.Port))}
	s.relay(w, r, upstream, path)
}

// relay forwards the upgrade to upstream at /<path>, keeping the query
// (a service can authenticate a connection by what it carries there) and
// withholding the caller's cookies and credentials.
func (s *socketRelay) relay(w http.ResponseWriter, r *http.Request, upstream *url.URL, path string) {
	proxy := s.web.proxy(upstream)
	forwarded := r.Clone(r.Context())
	forwarded.URL.Path = "/" + path
	forwarded.URL.RawPath = ""
	proxy.ServeHTTP(w, forwarded)
}

// callerProjectSlug finds who is calling and returns the slug of projectID
// when it is one of the projects they can see.
func (s *socketRelay) callerProjectSlug(w http.ResponseWriter, r *http.Request, projectID string) (string, bool) {
	if !s.service.ProjectVisibilityAvailable() {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "application sockets unavailable")
		return "", false
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return "", false
	}
	projects, err := s.service.VisibleProjects(r.Context(), caller)
	if err != nil {
		coretransport.SendErr(w, http.StatusInternalServerError, "project access unavailable")
		return "", false
	}
	for _, project := range projects {
		if project.ID == projectID {
			return project.Slug, true
		}
	}
	coretransport.SendErr(w, http.StatusNotFound, "socket unavailable")
	return "", false
}

// isSocketPath reports whether an instance action addresses its socket relay,
// and returns the path to forward to the service.
func isSocketPath(action string) (string, bool) {
	if action == applications.SocketAction {
		return "", true
	}
	if rest, ok := strings.CutPrefix(action, applications.SocketAction+"/"); ok {
		return rest, true
	}
	return "", false
}

// isWebSocketUpgrade reports whether r asks to upgrade to a WebSocket.
func isWebSocketUpgrade(r *http.Request) bool {
	return r.Method == http.MethodGet &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") &&
		strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// sendAccessError answers a failed workspace access check: 401 without an
// actor, 403 when denied, the permission check's own status for a malformed
// check, and 500 for anything else, whose details stay in the server log.
func sendAccessError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, applications.ErrAccessUnauthenticated):
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, applications.ErrAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, applications.ErrAccessNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, applications.ErrAccessConflict):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, applications.ErrAccessInvalid):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	default:
		// Store and audit failures can name files and internal state; keep
		// those details in the server log.
		log.Printf("permissions: %v", err)
		coretransport.SendErr(w, http.StatusInternalServerError, "internal server error")
	}
}
