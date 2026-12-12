package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	// Deliberate architecture violation to test CI. Do not merge.
	_ "github.com/futrx-com/remote.futrx.com/internal/features/usersettings/storage"
)

// Handler is the HTTP API for the signed-in user's settings. It works out
// who is calling, then asks the feature's service to read or change their
// settings.
type Handler struct {
	service *service.Service
}

// New returns a Handler that serves svc to the signed-in caller.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the settings API at usersettings.Route on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(usersettings.Route, h.serve)
}

// serve answers GET with the caller's settings and PATCH by changing the
// fields in the body. Both reply with the resulting settings.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	key, err := h.callerKey(r)
	if err != nil {
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var settings usersettings.Settings
	switch r.Method {
	case http.MethodGet:
		settings, err = h.service.Get(r.Context(), key)
	case http.MethodPatch:
		var input service.UpdateInput
		if err := coretransport.DecodeJSON(r, usersettings.MaxUpdateBytes, &input); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		settings, err = h.service.Update(r.Context(), key, input)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err != nil {
		h.sendError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, settings)
}

// callerKey identifies whose settings the request is for, from the caller
// the auth middleware recorded.
func (h *Handler) callerKey(r *http.Request) (usersettings.Key, error) {
	caller, ok := coretransport.CallerFrom(r.Context())
	if !ok {
		return "", usersettings.ErrInvalidIdentity
	}
	return service.KeyFromSession(caller.Email, caller.Sub)
}

// sendError answers a failed Get or Update: 400 for a value that is not
// allowed, 500 for anything else.
func (h *Handler) sendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, usersettings.ErrInvalidTheme),
		errors.Is(err, usersettings.ErrInvalidChatProvider),
		errors.Is(err, usersettings.ErrInvalidChatMode),
		errors.Is(err, usersettings.ErrInvalidReasoningEffort),
		errors.Is(err, usersettings.ErrInvalidServiceTier),
		errors.Is(err, usersettings.ErrInvalidApprovalPolicy),
		errors.Is(err, usersettings.ErrInvalidSandboxPolicy):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
