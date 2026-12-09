package httphandlers

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// socketAction is the path segment that relays a browser WebSocket to an
// instance's service, for an application that declares `socket` in its
// manifest. Backend routes carry no WebSocket; this is the route that does.
const socketAction = "socket"

// isSocketPath reports whether an instance action addresses its socket relay,
// and returns the path to forward to the service.
func isSocketPath(action string) (string, bool) {
	if action == socketAction {
		return "", true
	}
	if rest, ok := strings.CutPrefix(action, socketAction+"/"); ok {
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

// serveSocket relays a WebSocket from the signed-in browser to the service of a
// project application that declared a socket. It runs on Remote's own origin,
// so the browser's same-origin checks apply, and the caller must be a project
// member (the project handler checked that and that the instance belongs to
// the project) with access to the application. The upstream is always the
// project's own container on the declared port.
func (h *ApplicationsHandler) serveSocket(w http.ResponseWriter, r *http.Request, instanceID, projectID, path string) {
	if !isWebSocketUpgrade(r) {
		httptransport.SendErr(w, http.StatusBadRequest, "a WebSocket upgrade is required")
		return
	}
	target, ok, err := h.apps.ProjectSocketTarget(r.Context(), instanceID)
	if err != nil {
		httptransport.SendErr(w, http.StatusInternalServerError, "application unavailable")
		return
	}
	if !ok || target.ProjectID != projectID {
		httptransport.SendErr(w, http.StatusNotFound, "socket unavailable")
		return
	}
	slug, ok := h.callerProjectSlug(w, r, projectID)
	if !ok {
		return
	}
	if err := h.apps.RequireWebAccess(r.Context(), instanceID); err != nil {
		sendPermissionsError(w, err)
		return
	}
	upstream := &url.URL{Scheme: "http", Host: net.JoinHostPort(slug+".lxd", strconv.Itoa(target.Port))}
	h.relaySocket(w, r, upstream, path)
}

// relaySocket forwards the upgrade to upstream at /<path>, keeping the query
// (a service can authenticate a connection by what it carries there) and
// withholding the caller's cookies and credentials.
func (h *ApplicationsHandler) relaySocket(w http.ResponseWriter, r *http.Request, upstream *url.URL, path string) {
	proxy := newWebProxy(upstream, h.webScheme())
	if h.webTransport != nil {
		proxy.Transport = h.webTransport
	}
	forwarded := r.Clone(r.Context())
	forwarded.URL.Path = "/" + path
	forwarded.URL.RawPath = ""
	proxy.ServeHTTP(w, forwarded)
}

// callerProjectSlug authenticates the caller and returns the slug of one of the
// projects they can see.
func (h *ApplicationsHandler) callerProjectSlug(w http.ResponseWriter, r *http.Request, projectID string) (string, bool) {
	if h.auth == nil || h.projects == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "application sockets unavailable")
		return "", false
	}
	email, err := callerEmailFromRequest(r, h.auth)
	if err != nil || email == "" {
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return "", false
	}
	isAdmin, err := h.auth.IsAdmin(r.Context(), email)
	if err != nil {
		httptransport.SendErr(w, http.StatusInternalServerError, "project access unavailable")
		return "", false
	}
	projects, err := h.projects.ListVisible(r.Context(), email, isAdmin)
	if err != nil {
		httptransport.SendErr(w, http.StatusInternalServerError, "project access unavailable")
		return "", false
	}
	for _, project := range projects {
		if string(project.ID) == projectID {
			return project.Slug, true
		}
	}
	httptransport.SendErr(w, http.StatusNotFound, "socket unavailable")
	return "", false
}
