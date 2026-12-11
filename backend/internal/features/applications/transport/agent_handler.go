package transport

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// AgentHandler serves the agent tool API: an agent turn calls an
// application backend with the capability it was issued, never a session.
type AgentHandler struct{ apps AgentApplications }

// AgentApplications forwards an agent tool call to the backend the
// capability admits. The applications service implements it.
type AgentApplications interface {
	CallAgentApplication(context.Context, string, string, api.Request) (api.Response, error)
}

// NewAgentHandler builds the agent tool handler. apps may be nil, which
// answers every call 503.
func NewAgentHandler(apps AgentApplications) *AgentHandler {
	return &AgentHandler{apps}
}

// RegisterRoutes mounts the agent tool API on mux.
func (h *AgentHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(applications.AgentRoute, h.handle)
}

// handle forwards one agent tool call to its backend.
func (h *AgentHandler) handle(w http.ResponseWriter, r *http.Request) {
	if h.apps == nil {
		coretransport.SendErr(w, 503, "application tools unavailable")
		return
	}
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || scheme != "Bearer" || token == "" {
		coretransport.SendErr(w, 401, "capability required")
		return
	}
	appID, path, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, applications.AgentRoute), "/")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, applications.MaxAgentRequestBytes))
	if err != nil {
		coretransport.SendErr(w, 400, "body exceeds 64 KiB")
		return
	}
	response, err := h.apps.CallAgentApplication(r.Context(), token, appID, api.Request{Method: r.Method, Path: path, Query: r.URL.Query(), Body: body})
	if err != nil {
		status := 503
		if errors.Is(err, applications.ErrInvalidAgentGrant) {
			status = 401
		} else if errors.Is(err, api.ErrAgentAccess) {
			status = 403
		}
		coretransport.SendErr(w, status, err.Error())
		return
	}
	writeBackendResponse(w, response)
}
