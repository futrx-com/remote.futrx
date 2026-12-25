package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// Handler serves the management of a project's protected secrets. The
// project router checks access to the project before it calls this handler.
type Handler struct {
	vault *service.Service
}

// New returns the management routes over vault.
func New(vault *service.Service) *Handler {
	return &Handler{vault: vault}
}

// HandleProject serves /api/projects/{id}/vault and /vault/{key}. parts are
// the path segments after "vault". It never answers with a value. An error it
// does not know is returned for the project routes to answer.
func (h *Handler) HandleProject(w http.ResponseWriter, r *http.Request, id vault.ProjectID, email string, parts []string) error {
	if h.vault == nil {
		return h.sendError(w, vault.ErrUnavailable)
	}
	if len(parts) == 0 || parts[0] == "" {
		if r.Method != http.MethodGet {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return nil
		}
		secrets, err := h.vault.List(r.Context(), id)
		if err != nil {
			return h.sendError(w, err)
		}
		coretransport.SendJSON(w, http.StatusOK, secrets)
		return nil
	}
	key := parts[0]
	switch r.Method {
	case http.MethodPut:
		var input service.Input
		if err := coretransport.DecodeJSON(r, vault.RequestBodyLimit, &input); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return nil
		}
		saved, err := h.vault.Save(r.Context(), id, key, input, email)
		if err != nil {
			return h.sendError(w, err)
		}
		coretransport.SendJSON(w, http.StatusOK, saved)
	case http.MethodDelete:
		if err := h.vault.Delete(r.Context(), id, key); err != nil {
			return h.sendError(w, err)
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
	return nil
}

// sendError answers the module's own errors and returns any other.
func (h *Handler) sendError(w http.ResponseWriter, err error) error {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, vault.ErrUnavailable):
		status = http.StatusServiceUnavailable
	case errors.Is(err, vault.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, vault.ErrPlainSecret), errors.Is(err, vault.ErrVariableTaken), errors.Is(err, vault.ErrTooManySecrets):
		status = http.StatusConflict
	case errors.Is(err, vault.ErrInvalidKey), errors.Is(err, vault.ErrReservedKey), errors.Is(err, vault.ErrInvalidVariable), errors.Is(err, vault.ErrInvalidSite),
		errors.Is(err, vault.ErrInvalidAuth), errors.Is(err, vault.ErrInvalidRule), errors.Is(err, vault.ErrRulesRequired),
		errors.Is(err, vault.ErrTooManyRules), errors.Is(err, vault.ErrInvalidValue), errors.Is(err, vault.ErrValueRequired):
	default:
		return err
	}
	coretransport.SendErr(w, status, err.Error())
	return nil
}
