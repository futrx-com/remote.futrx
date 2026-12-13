package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"errors"
	"net/http"
	"strings"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessskills "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

type SkillHandler struct {
	skills *harnessskills.Catalog
}

func NewSkillHandler(skills *harnessskills.Catalog) *SkillHandler {
	return &SkillHandler{skills: skills}
}

func (h *SkillHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/skills", h.HandleCollection)
}

func (h *SkillHandler) HandleCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.skills == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "skills unavailable")
		return
	}

	items, err := h.skills.List(r.Context(), harnessskills.ListQuery{
		Provider:      harnessservice.ProviderID(strings.TrimSpace(r.URL.Query().Get("provider"))),
		ProjectID:     project.ID(strings.TrimSpace(r.URL.Query().Get("projectId"))),
		SessionCookie: sessionCookie(r),
	})
	if err != nil {
		sendSkillError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, items)
}

func sendSkillError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, harnessskills.ErrInvalidProvider):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, harnessskills.ErrProjectLookupUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, harnessskills.ErrProjectNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, harnessskills.ErrAuthenticationRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, harnessskills.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
