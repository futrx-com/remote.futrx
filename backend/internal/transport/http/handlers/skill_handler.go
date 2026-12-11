package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"errors"
	"net/http"
	"strings"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	serviceskills "github.com/futrx-com/remote.futrx.com/internal/service/skills"
)

type SkillHandler struct {
	skills *serviceskills.Catalog
}

func NewSkillHandler(skills *serviceskills.Catalog) *SkillHandler {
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

	items, err := h.skills.List(r.Context(), serviceskills.ListQuery{
		Provider:      serviceskills.Provider(strings.TrimSpace(r.URL.Query().Get("provider"))),
		ProjectID:     projectservice.ID(strings.TrimSpace(r.URL.Query().Get("projectId"))),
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
	case errors.Is(err, serviceskills.ErrInvalidProvider):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, serviceskills.ErrProjectLookupUnavailable):
		coretransport.SendErr(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, serviceskills.ErrProjectNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, serviceskills.ErrAuthenticationRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, serviceskills.ErrProjectAccessDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
