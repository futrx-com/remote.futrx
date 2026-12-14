package transport

import (
	"errors"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
)

// skillRoutes serves /api/skills: the skills a chat can select for a
// harness.
type skillRoutes struct {
	skills *skills.Catalog
	config Config
}

// registerRoutes mounts the skills route on mux.
func (s *skillRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/skills", s.handleCollection)
}

// handleCollection answers GET with the skills of ?provider=, the default
// harness when empty, in the project named by ?projectId=, or on the server.
// It answers 503 without a catalog.
func (s *skillRoutes) handleCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if s.skills == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "skills unavailable")
		return
	}

	items, err := s.skills.List(r.Context(), skills.ListQuery{
		Provider:      service.ProviderID(strings.TrimSpace(r.URL.Query().Get("provider"))),
		ProjectID:     strings.TrimSpace(r.URL.Query().Get("projectId")),
		SessionCookie: s.config.sessionToken(r),
	})
	if err != nil {
		sendSkillError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, items)
}

// sendSkillError answers a failed skills read: 400 for an unknown harness,
// 503 without a project lookup, 404 for an unknown project, 401 without a
// session, 403 without access, and 500 otherwise.
func sendSkillError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, skills.ErrInvalidProvider):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, skills.ErrProjectLookupUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, skills.ErrProjectNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, skills.ErrAuthenticationRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, skills.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
