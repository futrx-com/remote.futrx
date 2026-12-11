package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"context"
	"errors"
	"net/http"
	"strings"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/service/harness/capability"
)

type AgentCapabilitiesService interface {
	List(context.Context, harnesscapability.ListQuery) ([]harness.Capabilities, error)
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
		ProjectID:     projectservice.ID(strings.TrimSpace(r.URL.Query().Get("projectId"))),
		SessionCookie: sessionCookie(r),
		Refresh:       r.URL.Query().Get("refresh") == "1",
	})
	if err != nil {
		sendAgentCapabilitiesError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string][]harness.Capabilities{"providers": items})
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
