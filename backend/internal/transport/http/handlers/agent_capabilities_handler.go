package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"context"
	"errors"
	"net/http"
	"strings"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

type AgentCapabilitiesService interface {
	List(context.Context, harnesscapability.ListQuery) ([]harnessservice.Capabilities, error)
}

type AgentCapabilitiesHandler struct {
	catalog AgentCapabilitiesService
}

func NewAgentCapabilitiesHandler(catalog AgentCapabilitiesService) *AgentCapabilitiesHandler {
	return &AgentCapabilitiesHandler{catalog: catalog}
}

func (h *AgentCapabilitiesHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-capabilities", h.HandleCollection)
}

func (h *AgentCapabilitiesHandler) HandleCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.catalog == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "agent capabilities unavailable")
		return
	}
	items, err := h.catalog.List(r.Context(), harnesscapability.ListQuery{
		ProjectID:     project.ID(strings.TrimSpace(r.URL.Query().Get("projectId"))),
		SessionCookie: sessionCookie(r),
		Refresh:       r.URL.Query().Get("refresh") == "1",
	})
	if err != nil {
		sendAgentCapabilitiesError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string][]harnessservice.Capabilities{"providers": items})
}

func sendAgentCapabilitiesError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, harnesscapability.ErrProjectLookupUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, harnesscapability.ErrProjectNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, harnesscapability.ErrAuthenticationRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, harnesscapability.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
