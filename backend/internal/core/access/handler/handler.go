// Package handler serves the permission policy administration API under
// /api/admin/permissions: the registered definitions, roles, direct
// assignments, role bindings, and the caller's own effective decisions. The
// permission service decides who may read or change what; the handler only
// decodes requests and maps errors to status codes.
//
// It is a subpackage of core/access because it answers through
// core/transport, which itself depends on core/access.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

const (
	permissionsRequestLimit = 1 << 16
	permissionsRolesPath    = "/api/admin/permissions/roles"
)

// Handler serves the permission policy routes.
type Handler struct {
	permissions Permissions
}

// Permissions is the handler's narrow view of the permission policy.
// Authorization lives inside the service: reads require either management
// permission, and writes require the one that owns them.
type Permissions interface {
	Definitions(ctx context.Context) ([]access.Definition, error)
	Roles(ctx context.Context) ([]access.Role, error)
	Assignments(ctx context.Context) ([]access.Assignment, error)
	Bindings(ctx context.Context) ([]access.RoleBinding, error)
	SetAssignment(ctx context.Context, in access.AssignmentInput) (access.Assignment, error)
	RemoveAssignment(ctx context.Context, target access.AssignmentTarget) error
	BindRole(ctx context.Context, in access.BindingInput) (access.RoleBinding, error)
	UnbindRole(ctx context.Context, in access.BindingInput) error
	CreateRole(ctx context.Context, in access.RoleInput) (access.Role, error)
	UpdateRole(ctx context.Context, id string, in access.RoleInput) (access.Role, error)
	DeleteRole(ctx context.Context, id string, options access.DeleteRoleOptions) error
}

// permissionScopeBody is a scope in a request body.
type permissionScopeBody struct {
	Kind access.ScopeKind `json:"kind"`
	ID   string           `json:"id,omitempty"`
}

// permissionRuleBody is one rule of a role in a request body.
type permissionRuleBody struct {
	Permission access.Key    `json:"permission"`
	Effect     access.Effect `json:"effect"`
}

// permissionRoleBody is a role in a request body.
type permissionRoleBody struct {
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Rules       []permissionRuleBody `json:"rules"`
}

// permissionAssignmentBody is an assignment in a request body.
type permissionAssignmentBody struct {
	UserEmail  string              `json:"userEmail"`
	Permission access.Key          `json:"permission"`
	Effect     access.Effect       `json:"effect"`
	Scope      permissionScopeBody `json:"scope"`
}

// permissionBindingBody is a role binding in a request body.
type permissionBindingBody struct {
	UserEmail string              `json:"userEmail"`
	RoleID    string              `json:"roleId"`
	Scope     permissionScopeBody `json:"scope"`
}

// New returns a Handler over permissions.
func New(permissions Permissions) *Handler {
	return &Handler{permissions: permissions}
}

// RegisterRoutes mounts the permission policy routes on mux. The saved
// provider accounts route under the same prefix is served with the harness.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/permissions/effective", h.HandleEffective)
	mux.HandleFunc("/api/admin/permissions/definitions", h.HandleDefinitions)
	mux.HandleFunc(permissionsRolesPath, h.HandleRoles)
	mux.HandleFunc(permissionsRolesPath+"/", h.HandleRole)
	mux.HandleFunc("/api/admin/permissions/assignments", h.HandleAssignments)
	mux.HandleFunc("/api/admin/permissions/bindings", h.HandleBindings)
}

// scope returns the scope the body names.
func (s permissionScopeBody) scope() access.Scope {
	return access.Scope{Kind: s.Kind, ID: s.ID}
}

// input returns the role input the body describes.
func (b permissionRoleBody) input() access.RoleInput {
	rules := make([]access.RoleRule, 0, len(b.Rules))
	for _, rule := range b.Rules {
		rules = append(rules, access.RoleRule{Permission: rule.Permission, Effect: rule.Effect})
	}
	return access.RoleInput{Name: b.Name, Description: b.Description, Rules: rules}
}

// HandleDefinitions lists every registered permission.
func (h *Handler) HandleDefinitions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	definitions, err := h.permissions.Definitions(r.Context())
	if err != nil {
		SendError(w, err)
		return
	}
	if definitions == nil {
		definitions = []access.Definition{}
	}
	coretransport.SendJSON(w, http.StatusOK, map[string]any{"definitions": definitions})
}

// HandleRoles lists roles and creates one.
func (h *Handler) HandleRoles(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		roles, err := h.permissions.Roles(r.Context())
		if err != nil {
			SendError(w, err)
			return
		}
		if roles == nil {
			roles = []access.Role{}
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]any{"roles": roles})
	case http.MethodPost:
		var body permissionRoleBody
		if !decodePermissionsBody(w, r, &body) {
			return
		}
		role, err := h.permissions.CreateRole(r.Context(), body.input())
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, role)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleRole serves /api/admin/permissions/roles/{id}.
func (h *Handler) HandleRole(w http.ResponseWriter, r *http.Request) {
	id, err := url.PathUnescape(strings.Trim(strings.TrimPrefix(r.URL.Path, permissionsRolesPath), "/"))
	if err != nil || id == "" || strings.Contains(id, "/") {
		coretransport.SendErr(w, http.StatusBadRequest, "missing role id")
		return
	}
	switch r.Method {
	case http.MethodPut:
		var body permissionRoleBody
		if !decodePermissionsBody(w, r, &body) {
			return
		}
		role, err := h.permissions.UpdateRole(r.Context(), id, body.input())
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, role)
	case http.MethodDelete:
		options := access.DeleteRoleOptions{Unbind: r.URL.Query().Get("unbind") == "true"}
		if err := h.permissions.DeleteRole(r.Context(), id, options); err != nil {
			SendError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleAssignments lists, sets, and removes direct assignments.
func (h *Handler) HandleAssignments(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		assignments, err := h.permissions.Assignments(r.Context())
		if err != nil {
			SendError(w, err)
			return
		}
		if assignments == nil {
			assignments = []access.Assignment{}
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]any{"assignments": assignments})
	case http.MethodPost:
		var body permissionAssignmentBody
		if !decodePermissionsBody(w, r, &body) {
			return
		}
		assignment, err := h.permissions.SetAssignment(r.Context(), access.AssignmentInput{
			UserEmail:  body.UserEmail,
			Permission: body.Permission,
			Effect:     body.Effect,
			Scope:      body.Scope.scope(),
		})
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, assignment)
	case http.MethodDelete:
		query := r.URL.Query()
		email, permission := query.Get("userEmail"), query.Get("permission")
		if email == "" || permission == "" || query.Get("scopeKind") == "" {
			coretransport.SendErr(w, http.StatusBadRequest, "userEmail, permission and scopeKind are required")
			return
		}
		err := h.permissions.RemoveAssignment(r.Context(), access.AssignmentTarget{
			UserEmail:  email,
			Permission: access.Key(permission),
			Scope:      queryPermissionScope(query),
		})
		if err != nil {
			SendError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// HandleBindings lists, creates, and removes role bindings.
func (h *Handler) HandleBindings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		bindings, err := h.permissions.Bindings(r.Context())
		if err != nil {
			SendError(w, err)
			return
		}
		if bindings == nil {
			bindings = []access.RoleBinding{}
		}
		coretransport.SendJSON(w, http.StatusOK, map[string]any{"bindings": bindings})
	case http.MethodPost:
		var body permissionBindingBody
		if !decodePermissionsBody(w, r, &body) {
			return
		}
		binding, err := h.permissions.BindRole(r.Context(), access.BindingInput{
			RoleID:    body.RoleID,
			UserEmail: body.UserEmail,
			Scope:     body.Scope.scope(),
		})
		if err != nil {
			SendError(w, err)
			return
		}
		coretransport.SendJSON(w, http.StatusOK, binding)
	case http.MethodDelete:
		query := r.URL.Query()
		email, roleID := query.Get("userEmail"), query.Get("roleId")
		if email == "" || roleID == "" || query.Get("scopeKind") == "" {
			coretransport.SendErr(w, http.StatusBadRequest, "userEmail, roleId and scopeKind are required")
			return
		}
		err := h.permissions.UnbindRole(r.Context(), access.BindingInput{
			RoleID:    roleID,
			UserEmail: email,
			Scope:     queryPermissionScope(query),
		})
		if err != nil {
			SendError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// queryPermissionScope reads the scopeKind and scopeId query parameters.
func queryPermissionScope(query url.Values) access.Scope {
	return access.Scope{
		Kind: access.ScopeKind(query.Get("scopeKind")),
		ID:   query.Get("scopeId"),
	}
}

// decodePermissionsBody reads at most permissionsRequestLimit bytes of JSON
// into into, answering 400 and reporting false when it does not parse.
func decodePermissionsBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, permissionsRequestLimit)).Decode(into); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

// SendError answers err from the permission service: 401 without an actor,
// 403 for a denial, 404 for an unknown role, 409 for a role still bound, 400
// for invalid input, and 500 with the details kept in the server log
// otherwise.
func SendError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, access.ErrActorRequired):
		coretransport.SendErr(w, http.StatusUnauthorized, "authentication required")
	case errors.Is(err, access.ErrDenied):
		coretransport.SendErr(w, http.StatusForbidden, err.Error())
	case errors.Is(err, access.ErrRoleNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, access.ErrRoleInUse):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, access.ErrInvalidRole),
		errors.Is(err, access.ErrInvalidScope),
		errors.Is(err, access.ErrInvalidEffect),
		errors.Is(err, access.ErrUnknownPermission),
		errors.Is(err, access.ErrUserNotRegistered):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	default:
		// Store and audit failures can name files and internal state; keep
		// those details in the server log.
		log.Printf("permissions: %v", err)
		coretransport.SendErr(w, http.StatusInternalServerError, "internal server error")
	}
}

// HandleEffective exposes only the authenticated actor's current decisions.
func (h *Handler) HandleEffective(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, 405, "method not allowed")
		return
	}
	service, ok := h.permissions.(interface {
		Effective(context.Context, access.Scope) (map[access.Key]bool, error)
	})
	if !ok {
		coretransport.SendErr(w, 503, "permissions unavailable")
		return
	}
	scope := access.PlatformScope()
	if id := r.URL.Query().Get("projectId"); id != "" {
		scope = access.ProjectScope(id)
	}
	decisions, err := service.Effective(r.Context(), scope)
	if err != nil {
		SendError(w, err)
		return
	}
	coretransport.SendJSON(w, 200, decisions)
}
