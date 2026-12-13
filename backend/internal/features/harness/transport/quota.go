package transport

import (
	"net/http"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
)

// quotaRoutes serves /api/agent-quota, the Usage tab's plan-limits section.
type quotaRoutes struct {
	quota         Quota
	accountAccess *accountaccess.Service
	config        Config
}

// quotaResponse lists readings by provider account. Account IDs are the
// saved-account IDs from the agent-auth snapshot, which owns their labels.
type quotaResponse struct {
	Accounts []quota.AccountView `json:"accounts"`
}

// registerRoutes mounts the quota route on mux.
func (q *quotaRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-quota", q.handle)
}

// handle answers any signed-in user, or any caller on an install without
// application authentication, with the readings of the accounts they may
// see.
//
// Each request first lets the service ask the providers for current plan
// limits, as Claude Code's /usage and Codex's /status do; the service shares
// one answer between requests for a while. An empty list is a real answer,
// not an error: an install without a subscription login has no plan to show.
func (q *quotaRoutes) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if q.quota == nil {
		sendQuota(w, nil)
		return
	}
	if !q.config.requireSignedIn(w, r) {
		return
	}
	q.quota.Refresh(r.Context())
	accounts := q.quota.View()
	if q.accountAccess != nil {
		visible := make([]quota.AccountView, 0, len(accounts))
		for _, a := range accounts {
			allowed, err := q.accountAccess.CanViewAccount(r.Context(), service.ProviderID(a.Provider), a.AccountID)
			if err != nil {
				sendAccessError(w, err)
				return
			}
			if allowed {
				visible = append(visible, a)
			}
		}
		accounts = visible
	}
	sendQuota(w, accounts)
}

// sendQuota answers accounts, an empty list when there are none.
func sendQuota(w http.ResponseWriter, accounts []quota.AccountView) {
	if accounts == nil {
		accounts = []quota.AccountView{}
	}
	coretransport.SendJSON(w, http.StatusOK, quotaResponse{Accounts: accounts})
}
