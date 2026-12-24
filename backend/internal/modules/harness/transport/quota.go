package transport

import (
	"math"
	"net/http"
	"strconv"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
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

// quotaHistory is the optional historical view of the same account data.
type quotaHistory interface {
	History(string) []quota.AccountView
}

// registerRoutes mounts the quota route on mux.
func (q *quotaRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-quota", q.handle)
}

// handle answers any signed-in user, or any caller on an install without
// application authentication, with the readings of the accounts they may
// see.
//
// Current readings share a refresh. Historical requests read stored
// snapshots only. An install without a subscription can return an empty list.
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
	query := r.URL.Query()
	var accounts []quota.AccountView
	if history, ok := q.quota.(quotaHistory); ok && (query.Get("history") == "true" || query.Get("runId") != "") {
		accounts = history.History(query.Get("runId"))
	} else {
		q.quota.Refresh(r.Context())
		accounts = q.quota.View()
	}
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
	if query.Has("weeklyBudgetUsd") {
		budget, err := strconv.ParseFloat(query.Get("weeklyBudgetUsd"), 64)
		if err != nil || math.IsNaN(budget) || math.IsInf(budget, 0) || budget < 0 || query.Get("runId") == "" {
			coretransport.SendErr(w, http.StatusBadRequest, "weeklyBudgetUsd requires a nonnegative amount and a runId")
			return
		}
		for _, account := range accounts {
			for i := range account.History {
				account.History[i].AllocateWeeklyBudget(budget)
			}
		}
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
