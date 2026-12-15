package transport

import (
	"errors"
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

// accountTargetRoutes serves /api/admin/permissions/accounts: the saved
// provider accounts a permission can be assigned on. The rest of the
// permission policy API is core/access/handler.
type accountTargetRoutes struct {
	accounts *accountaccess.Service
}

// registerRoutes mounts the accounts route on mux.
func (a *accountTargetRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/permissions/accounts", a.handle)
	mux.HandleFunc("/api/admin/harness-accounts", a.assignments)
}

// handle answers GET with the account targets the caller may manage, or 503
// without the account policy.
func (a *accountTargetRoutes) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if a.accounts == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "accounts unavailable")
		return
	}
	targets, err := a.accounts.Targets(r.Context())
	if err != nil {
		sendAccessError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, targets)
}

// assignments lets an administrator replace one user's selection by
// revision. The client sends account keys, never credential data.
func (a *accountTargetRoutes) assignments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller, ok := coretransport.RequireCaller(w, r)
	if !ok {
		return
	}
	if !caller.IsAdmin {
		coretransport.SendErr(w, http.StatusForbidden, "admin only")
		return
	}
	owners := a.accounts.Owners()
	if owners == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "account assignments unavailable")
		return
	}
	var result auth.AccountAssignments
	var err error
	switch r.Method {
	case http.MethodGet:
		result, err = owners.Assignments(r.Context())
	case http.MethodPut:
		var input struct {
			Email    string   `json:"email"`
			Revision *uint64  `json:"revision"`
			Keys     []string `json:"keys"`
		}
		if readJSONBody(r, &input) != nil || input.Revision == nil || input.Keys == nil || input.Email == "" {
			coretransport.SendErr(w, http.StatusBadRequest, "email, revision and account keys are required")
			return
		}
		result, err = owners.Assign(r.Context(), input.Email, *input.Revision, input.Keys)
	default:
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if errors.Is(err, auth.ErrAssignmentConflict) || errors.Is(err, auth.ErrAssignmentBusy) {
		coretransport.SendErr(w, http.StatusConflict, err.Error())
		return
	}
	if errors.Is(err, auth.ErrAccountNotFound) {
		coretransport.SendErr(w, http.StatusNotFound, "user or account not found")
		return
	}
	if err != nil {
		sendAccessError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, result)
}
