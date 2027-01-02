package transport

import (
	"errors"
	"log"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

// Handler serves the management of a project's protected secrets, for which
// the project router checks access to the project first, and the signed-in
// user's variable review notice.
type Handler struct {
	vault *service.Service
}

// New returns the management routes over vault.
func New(vault *service.Service) *Handler {
	return &Handler{vault: vault}
}

// RegisterRoutes mounts the notice on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(vault.NoticeRoute, h.serveNotice)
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
		// A stale form that promises app-only access must not create a shared mailbox.
		var body struct {
			service.Input
			LegacyAppID string `json:"appId"`
		}
		if err := coretransport.DecodeJSON(r, vault.RequestBodyLimit, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return nil
		}
		if body.LegacyAppID != "" {
			coretransport.SendErr(w, http.StatusBadRequest, "Mailboxes are now shared within the project. Refresh before saving.")
			return nil
		}
		saved, err := h.vault.Save(r.Context(), id, key, body.Input, email)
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

// serveNotice lists projects to review or dismisses the notice for the caller.
func (h *Handler) serveNotice(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.CallerFrom(r.Context())
	if !ok || caller.Email == "" {
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}
	if h.vault == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, vault.ErrUnavailable.Error())
		return
	}
	switch r.Method {
	case http.MethodGet:
		notices, err := h.vault.Notice(r.Context(), caller.Email)
		if err != nil {
			log.Printf("vault: read the variable review notice: %v", err)
			coretransport.SendErr(w, http.StatusInternalServerError, "could not read the notice")
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string][]vault.ReviewProject{"projects": notices})
	case http.MethodDelete:
		if err := h.vault.Dismiss(caller.Email); err != nil {
			log.Printf("vault: close the variable review notice: %v", err)
			coretransport.SendErr(w, http.StatusInternalServerError, "could not close the notice")
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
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
	case errors.Is(err, vault.ErrInvalidLogin), errors.Is(err, vault.ErrHostKey), errors.Is(err, vault.ErrPrivateKey),
		errors.Is(err, vault.ErrInvalidKey), errors.Is(err, vault.ErrReservedKey), errors.Is(err, vault.ErrInvalidSite),
		errors.Is(err, vault.ErrInvalidValue), errors.Is(err, vault.ErrValueRequired):
	default:
		return err
	}
	coretransport.SendErr(w, status, err.Error())
	return nil
}
