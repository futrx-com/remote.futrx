package transport

import (
	"errors"
	"net/http"
	"net/url"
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

// registerRoutes mounts the quota routes on mux.
func (q *quotaRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-quota", q.handle)
	mux.HandleFunc("/api/agent-quota/history", q.handleHistory)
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
	visible := make([]quota.AccountView, 0, len(accounts))
	for _, a := range accounts {
		allowed, err := q.canView(r)(a.Provider, a.AccountID)
		if err != nil {
			sendAccessError(w, err)
			return
		}
		if allowed {
			visible = append(visible, a)
		}
	}
	sendQuota(w, visible)
}

// handleHistory answers a caller that handle would answer with a page of the
// past readings of the accounts they may see. It asks no provider for new
// ones. Entries name a run only when the caller asks for that run, so the
// timeline does not show who else used an account.
func (q *quotaRoutes) handleHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if q.quota == nil {
		coretransport.SendJSON(w, http.StatusOK, quota.HistoryPage{Readings: []quota.QuotaReading{}})
		return
	}
	if !q.config.requireSignedIn(w, r) {
		return
	}
	query, err := historyQuery(r.URL.Query())
	if err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// The filter's own error is an access failure, answered as one.
	var accessErr error
	page, err := q.quota.History(r.Context(), query, func(provider, accountID string) (bool, error) {
		allowed, err := q.canView(r)(provider, accountID)
		accessErr = err
		return allowed, err
	})
	switch {
	case accessErr != nil:
		sendAccessError(w, accessErr)
	case errors.Is(err, quota.ErrInvalidHistoryQuery):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case err != nil:
		coretransport.SendErr(w, http.StatusInternalServerError, err.Error())
	default:
		coretransport.SendJSON(w, http.StatusOK, page)
	}
}

// canView returns the filter for the accounts r's caller may see: all of them
// on an install without account permissions.
func (q *quotaRoutes) canView(r *http.Request) quota.AccountFilter {
	return func(provider, accountID string) (bool, error) {
		if q.accountAccess == nil {
			return true, nil
		}
		return q.accountAccess.CanViewAccount(r.Context(), service.ProviderID(provider), accountID)
	}
}

// historyQuery reads the filters, window, and page of a history request.
func historyQuery(values url.Values) (quota.HistoryQuery, error) {
	query := quota.HistoryQuery{
		Provider: values.Get("provider"), AccountID: values.Get("accountId"),
		RunID: values.Get("runId"), Cursor: values.Get("cursor"),
	}
	var limit int64
	for name, field := range map[string]*int64{"from": &query.From, "to": &query.To, "limit": &limit} {
		if values.Get(name) == "" {
			continue
		}
		parsed, err := strconv.ParseInt(values.Get(name), 10, 64)
		if err != nil || parsed < 0 {
			return query, errors.New("invalid " + name)
		}
		*field = parsed
	}
	query.Limit = int(limit)
	return query, nil
}

// sendQuota answers accounts, an empty list when there are none.
func sendQuota(w http.ResponseWriter, accounts []quota.AccountView) {
	if accounts == nil {
		accounts = []quota.AccountView{}
	}
	coretransport.SendJSON(w, http.StatusOK, quotaResponse{Accounts: accounts})
}
