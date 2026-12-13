package httphandlers

import (
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"

	"net/http"

	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
)

// PermissionAccountsHandler serves /api/admin/permissions/accounts: the saved
// provider accounts a permission can be assigned on. It stays with the
// harness; the rest of the permission policy API is core/access/handler.
type PermissionAccountsHandler struct {
	accounts *harnessaccountaccess.Service
}

// NewPermissionAccountsHandler returns a handler over accounts. A nil
// accounts answers 503.
func NewPermissionAccountsHandler(accounts *harnessaccountaccess.Service) *PermissionAccountsHandler {
	return &PermissionAccountsHandler{accounts: accounts}
}

// RegisterRoutes mounts the accounts route on mux.
func (h *PermissionAccountsHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/admin/permissions/accounts", h.HandleAccounts)
}

// HandleAccounts lists the account targets the caller may manage.
func (h *PermissionAccountsHandler) HandleAccounts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, 405, "method not allowed")
		return
	}
	if h.accounts == nil {
		coretransport.SendErr(w, 503, "accounts unavailable")
		return
	}
	targets, err := h.accounts.Targets(r.Context())
	if err != nil {
		accesshandler.SendError(w, err)
		return
	}
	coretransport.SendJSON(w, 200, targets)
}
