package transport

import (
	"errors"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/capability"
)

// capabilityRoutes serves /api/agent-capabilities: what each provider can do
// on the host, or in a project's container.
type capabilityRoutes struct {
	catalog Capabilities
	config  Config
}

// registerRoutes mounts the capabilities route on mux.
func (c *capabilityRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-capabilities", c.handleCollection)
}

// handleCollection answers GET with the catalogs of the host, or of the
// project named by ?projectId=, from the cache unless ?refresh=1. It answers
// 503 without a catalog.
func (c *capabilityRoutes) handleCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if c.catalog == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "agent capabilities unavailable")
		return
	}
	items, err := c.catalog.List(r.Context(), capability.ListQuery{
		ProjectID:     strings.TrimSpace(r.URL.Query().Get("projectId")),
		SessionCookie: c.config.sessionToken(r),
		Refresh:       r.URL.Query().Get("refresh") == "1",
	})
	if err != nil {
		sendCapabilityError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, map[string][]service.Capabilities{"providers": items})
}

// sendCapabilityError answers a failed catalog read: 503 without a project
// lookup, 404 for an unknown project, 401 without a session, 403 without
// access, and 500 otherwise.
func sendCapabilityError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, capability.ErrProjectLookupUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, capability.ErrProjectNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, capability.ErrAuthenticationRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, capability.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
