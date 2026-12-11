package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

// Handler exposes the server feature's routes: the server info every
// signed-in user may read, and the admin-only release update flow: read the
// current status, check origin for newer release tags, read a release's
// notes, and start the safe application or infrastructure path toward one.
// It works out who is calling, reads the request, and asks the service,
// which decides what the caller may do.
type Handler struct {
	service *service.Service
}

// applyRequest is the POST /api/admin/update/apply request body. An empty
// or missing Tag selects the newest release on origin.
type applyRequest struct {
	Tag string `json:"tag"`
}

// New returns a Handler for svc.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the server info and update routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(server.InfoRoute, h.handleInfo)
	mux.HandleFunc(server.StatusRoute, h.handleStatus)
	mux.HandleFunc(server.CheckRoute, h.handleCheck)
	mux.HandleFunc(server.ApplyRoute, h.handleApply)
	mux.HandleFunc(server.ReleaseNotesRoute, h.handleReleaseNotes)
}

// handleInfo answers GET with the server info.
func (h *Handler) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	coretransport.SendJSON(w, http.StatusOK, h.service.Info(r.Context(), caller))
}

// handleReleaseNotes answers GET with the notes of the release in the tag
// query parameter.
func (h *Handler) handleReleaseNotes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	notes, err := h.service.ReleaseNotes(r.Context(), caller, r.URL.Query().Get("tag"))
	if err != nil {
		sendError(w, err, http.StatusBadGateway)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, notes)
}

// handleStatus answers GET with the update status.
func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	status, err := h.service.Status(r.Context(), caller)
	if err != nil {
		sendError(w, err, http.StatusInternalServerError)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, status)
}

// handleCheck answers POST by checking origin for a newer release.
func (h *Handler) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	status, err := h.service.Check(r.Context(), caller)
	if err != nil {
		sendError(w, err, http.StatusInternalServerError)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, status)
}

// handleApply answers POST by starting an update toward the tag in the
// optional body. The caller is authorized before the body is read, so a
// non-administrator is refused whatever they sent.
func (h *Handler) handleApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if err := h.service.Authorize(caller); err != nil {
		sendError(w, err, http.StatusInternalServerError)
		return
	}
	var body applyRequest
	if r.ContentLength != 0 {
		if err := coretransport.DecodeJSON(r, server.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid request")
			return
		}
	}
	status, err := h.service.Apply(r.Context(), caller, body.Tag)
	if err != nil {
		sendError(w, err, http.StatusInternalServerError)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, status)
}

// sendError answers a failed service call with the error's message: 403 for
// a caller who is not an administrator, 400 for a release tag that is invalid
// or not on origin, 409 while an update is running, and fallback for
// anything else.
func sendError(w http.ResponseWriter, err error, fallback int) {
	switch {
	case errors.Is(err, server.ErrAdminRequired):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, server.ErrInvalidReleaseTag),
		errors.Is(err, server.ErrNoReleaseTag),
		errors.Is(err, server.ErrUnknownTag):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, server.ErrUpdateInProgress):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	default:
		coretransport.SendErr(w, fallback, err.Error())
	}
}
