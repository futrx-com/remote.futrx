package httphandlers

import (
	"context"
	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/accountaccess"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
	"net/http"
)

// HarnessQuotaService reports each provider account's plan windows, asking the
// providers again when its last answer is out of date.
type AgentQuotaService interface {
	Refresh(ctx context.Context)
	View() []harnessquota.AccountView
}

// HarnessQuotaHandler serves the Usage tab's plan-limits section.
type AgentQuotaHandler struct {
	accountAccess *harnessaccountaccess.Service
	quota         AgentQuotaService
	auth          *authservice.Service
}

// harnessQuotaResponse lists readings by provider account. Account IDs are the
// saved-account IDs from the agent-auth snapshot, which owns their labels.
type agentQuotaResponse struct {
	Accounts []harnessquota.AccountView `json:"accounts"`
}

func NewAgentQuotaHandler(quota AgentQuotaService, auth *authservice.Service) *AgentQuotaHandler {
	return &AgentQuotaHandler{quota: quota, auth: auth}
}

func (h *AgentQuotaHandler) WithAccountAccess(access *harnessaccountaccess.Service) *AgentQuotaHandler {
	h.accountAccess = access
	return h
}

func (h *AgentQuotaHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-quota", h.handle)
}

// handle answers any signed-in user, or any caller on an install without
// application authentication.
//
// Each request first lets the service ask the providers for current plan
// limits, as Claude Code's /usage and Codex's /status do; the service shares
// one answer between requests for a while. An empty list is a real answer,
// not an error: an install without a subscription login has no plan to show.
func (h *AgentQuotaHandler) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		httptransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h == nil || h.quota == nil {
		sendAgentQuota(w, nil)
		return
	}
	if h.auth != nil {
		email, err := httptransport.NewPrincipalResolver(h.auth).Email(r)
		if err != nil || email == "" {
			httptransport.SendErr(w, http.StatusUnauthorized, "authentication required")
			return
		}
	}
	h.quota.Refresh(r.Context())
	accounts := h.quota.View()
	if h.accountAccess != nil {
		visible := make([]harnessquota.AccountView, 0, len(accounts))
		for _, a := range accounts {
			allowed, err := h.accountAccess.CanViewAccount(r.Context(), harness.ProviderID(a.Provider), a.AccountID)
			if err != nil {
				accesshandler.SendError(w, err)
				return
			}
			if allowed {
				visible = append(visible, a)
			}
		}
		accounts = visible
	}
	sendAgentQuota(w, accounts)
}

func sendAgentQuota(w http.ResponseWriter, accounts []harnessquota.AccountView) {
	if accounts == nil {
		accounts = []harnessquota.AccountView{}
	}
	httptransport.SendJSON(w, http.StatusOK, agentQuotaResponse{Accounts: accounts})
}
