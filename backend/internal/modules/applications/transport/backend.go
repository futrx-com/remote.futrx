package transport

import (
	"io"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// backendProxy forwards a browser's request to an instance's Go backend and
// its answer back, withholding credentials in both directions.
type backendProxy struct {
	service *service.Service
}

// isBackendPath reports whether an instance action addresses its backend, and
// returns the path to forward, relative to the /backend/ prefix.
func isBackendPath(action string) (string, bool) {
	if action == applications.BackendAction {
		return "", true
	}
	if rest, ok := strings.CutPrefix(action, applications.BackendAction+"/"); ok {
		return rest, true
	}
	return "", false
}

// serve answers the two things an instance's backend route does: GET on
// the bare prefix describes the backend, and anything deeper is forwarded to it.
//
// Authorization has already established that the caller may reach this
// instance — project membership for a project install, being signed in for a
// global one. What the backend will do for them is the backend's decision, made
// against the caller the service stamps onto the request; the application's `access`
// level is the only part of that the platform enforces itself.
func (p *backendProxy) serve(w http.ResponseWriter, r *http.Request, id, path string) {
	if p.service == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "applications unavailable")
		return
	}
	// A backend is told who is asking so it can authorize them itself, so an
	// unidentifiable caller is refused here rather than reaching one
	// anonymously.
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}

	if path == "" {
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		descriptor, err := p.service.DescribeBackend(r.Context(), id, caller)
		if err != nil {
			sendAppError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, descriptor)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, applications.MaxBackendRequestBytes+1))
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "unreadable request body")
		return
	}
	if len(body) > applications.MaxBackendRequestBytes {
		coretransport.SendErr(w, http.StatusRequestEntityTooLarge, "backend request too large")
		return
	}
	response, err := p.service.CallBackend(r.Context(), id, api.Request{
		Method:  r.Method,
		Path:    path,
		Query:   r.URL.Query(),
		Headers: forwardableHeaders(r.Header),
		Body:    body,
	}, caller)
	if err != nil {
		sendAppError(w, err)
		return
	}
	writeBackendResponse(w, response)
}

// forwardableHeaders copies the request headers a backend may usefully read.
// Credentials are withheld: the backend is told who the caller is through
// Request.Caller, and giving it their session cookie as well would hand every
// backend the ability to act as them against the rest of the API.
func forwardableHeaders(header http.Header) map[string][]string {
	forwarded := make(map[string][]string, len(header))
	for name, values := range header {
		lower := strings.ToLower(name)
		if isHopByHop(lower) || lower == "cookie" || lower == "authorization" {
			continue
		}
		forwarded[name] = append([]string(nil), values...)
	}
	return forwarded
}

// writeBackendResponse turns a backend's answer back into an HTTP response.
// Set-Cookie is dropped because a backend's response is same-origin with the
// SPA and must not be able to write the session; the content type is pinned
// with nosniff for the same reason ui/ assets are.
func writeBackendResponse(w http.ResponseWriter, response api.Response) {
	for name, values := range response.Headers {
		lower := strings.ToLower(name)
		if lower == "clear-site-data" || lower == "cache-control" && w.Header().Get("Cache-Control") != "" {
			continue
		}
		if isHopByHop(lower) || lower == "set-cookie" || lower == "content-length" {
			continue
		}
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")

	status := response.Status
	if status < 100 || status > 599 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(response.Body)
}

// isHopByHop reports whether a lower-case header name belongs to one
// connection, so it must not be copied across a forwarding boundary in either
// direction.
func isHopByHop(name string) bool {
	switch name {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
		"te", "trailer", "transfer-encoding", "upgrade":
		return true
	}
	return false
}
