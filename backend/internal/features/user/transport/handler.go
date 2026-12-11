package transport

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	"github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// Handler exposes admin-only CRUD for the users directory. Every route asks
// the service whether the caller is an administrator before it reads the
// request, so a registered non-admin who fishes for the URL hits a clean 403
// (the broader API gate only checks that the caller is registered).
type Handler struct {
	service *service.Service
}

// inviteRequest is the POST /api/admin/users request body.
type inviteRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

// roleRequest is the PUT /api/admin/users/{email}/role request body.
type roleRequest struct {
	Role string `json:"role"`
}

// New returns a Handler for svc.
func New(svc *service.Service) *Handler {
	return &Handler{service: svc}
}

// RegisterRoutes mounts the users routes on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc(user.UsersRoute, h.handleCollection)
	mux.HandleFunc(user.UserRoute, h.handleResource)
}

// handleCollection answers GET with every user and POST by inviting one.
func (h *Handler) handleCollection(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if err := h.service.AuthorizeAdmin(caller); err != nil {
		sendError(w, err)
		return
	}

	switch r.Method {
	case http.MethodGet:
		list, err := h.service.List(r.Context())
		if err != nil {
			sendError(w, err)
			return
		}
		if list == nil {
			list = []service.User{}
		}
		coretransport.SendJSON(w, http.StatusOK, list)

	case http.MethodPost:
		if err := h.service.AuthorizeInvite(caller); err != nil {
			sendError(w, err)
			return
		}
		var body inviteRequest
		if err := coretransport.DecodeJSON(r, user.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		role := service.NormalizeRole(body.Role)
		if !service.ValidRole(role) {
			coretransport.SendErr(w, http.StatusBadRequest, "role must be 'admin' or empty")
			return
		}
		u, err := h.service.Invite(r.Context(), caller, body.Email, role)
		if err != nil {
			sendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusCreated, u)

	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleResource answers PUT .../{email}/role by changing that user's role
// and DELETE .../{email} by removing them. A DELETE ignores anything after
// the email.
func (h *Handler) handleResource(w http.ResponseWriter, r *http.Request) {
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if err := h.service.AuthorizeAdmin(caller); err != nil {
		sendError(w, err)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, user.UserRoute)
	parts := strings.SplitN(rest, "/", 2)
	emailRaw := parts[0]
	if emailRaw == "" {
		coretransport.SendErr(w, http.StatusBadRequest, "missing email")
		return
	}
	email, err := url.PathUnescape(emailRaw)
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid email path")
		return
	}

	if len(parts) == 2 && parts[1] == user.RoleSegment {
		if r.Method != http.MethodPut {
			coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body roleRequest
		if err := coretransport.DecodeJSON(r, user.MaxRequestBytes, &body); err != nil {
			coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
			return
		}
		role := service.NormalizeRole(body.Role)
		if !service.ValidRole(role) {
			coretransport.SendErr(w, http.StatusBadRequest, "role must be 'admin' or empty")
			return
		}
		u, err := h.service.SetRole(r.Context(), caller, email, role)
		if err != nil {
			sendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, u)
		return
	}

	switch r.Method {
	case http.MethodDelete:
		if err := h.service.Remove(r.Context(), caller, email); err != nil {
			sendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// sendError answers a failed service call: 403 for a caller who is not an
// administrator, 400 for an invalid email or role, 404 for an unknown user,
// 409 when the change is refused, and 500 for anything else.
func sendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, user.ErrAdminRequired):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, user.ErrInvalidEmail), errors.Is(err, user.ErrInvalidRole):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, user.ErrNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, user.ErrAlreadyExists),
		errors.Is(err, user.ErrCannotDemoteLastAdmin),
		errors.Is(err, user.ErrCannotRemoveLastAdmin),
		errors.Is(err, user.ErrGoogleSignInRequired),
		errors.Is(err, user.ErrCannotDemoteLocalAdmin),
		errors.Is(err, user.ErrCannotRemoveLocalAdmin):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	default:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	}
}
