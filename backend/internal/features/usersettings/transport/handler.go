package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// Handler is the HTTP API for the signed-in user's settings. It works out
// who is calling, then asks the feature's service to read or change their
// settings.
type Handler struct {
	service  *service.Service
	sessions sessionLookup
}

// sessionLookup finds the signed-in user from their session cookie. The auth
// service implements it. It goes away once a shared principal-in-context
// mechanism exists (see the feature README).
type sessionLookup interface {
	CurrentSession(ctx context.Context, cookieValue string) (*serviceauth.Session, error)
}

// New returns a Handler that serves svc to the user found through sessions.
func New(svc *service.Service, sessions sessionLookup) *Handler {
	return &Handler{service: svc, sessions: sessions}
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
		httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
		return
	}

	var settings service.Settings
	switch r.Method {
	case http.MethodGet:
		settings, err = h.service.Get(r.Context(), key)
	case http.MethodPatch:
		var input service.UpdateInput
		if err := json.NewDecoder(io.LimitReader(r.Body, usersettings.MaxUpdateBytes)).Decode(&input); err != nil {
			httptransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		settings, err = h.service.Update(r.Context(), key, input)
	default:
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if err != nil {
		h.sendError(w, err)
		return
	}
	httptransport.SendJSON(w, http.StatusOK, settings)
}

// callerKey identifies whose settings the request is for.
func (h *Handler) callerKey(r *http.Request) (service.Key, error) {
	session, err := h.sessions.CurrentSession(r.Context(), httptransport.SessionCookieValue(r))
	if err != nil {
		return "", err
	}
	if session == nil {
		return "", usersettings.ErrInvalidIdentity
	}
	return service.KeyFromSession(session.Email, session.Sub)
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
		httptransport.SendErr(w, http.StatusBadRequest, err.Error())
	default:
		httptransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
