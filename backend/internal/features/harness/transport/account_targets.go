package transport

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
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
