package httphandlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnesscapability "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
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
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.catalog == nil {
		httptransport.SendErr(w, http.StatusServiceUnavailable, "agent capabilities unavailable")
		return
	}
	items, err := h.catalog.List(r.Context(), harnesscapability.ListQuery{
		ProjectID:     projectservice.ID(strings.TrimSpace(r.URL.Query().Get("projectId"))),
		SessionCookie: httptransport.SessionCookieValue(r),
		Refresh:       r.URL.Query().Get("refresh") == "1",
	})
	if err != nil {
		sendAgentCapabilitiesError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, map[string][]harness.Capabilities{"providers": items})
}

func sendAgentCapabilitiesError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, harnesscapability.ErrProjectLookupUnavailable):
		httptransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, harnesscapability.ErrProjectNotFound):
		httptransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, harnesscapability.ErrAuthenticationRequired):
		httptransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, harnesscapability.ErrProjectAccessDenied):
		httptransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		httptransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
