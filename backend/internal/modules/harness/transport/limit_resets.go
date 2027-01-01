package transport

import (
	"errors"
	"log"
	"net/http"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
)

// limitResetRoutes serves /api/agent-limit-resets, where administrators see
// and use the usage-limit resets saved up on the connected plans.
type limitResetRoutes struct {
	quota  Quota
	config Config
}

// limitResetsResponse lists the resets by provider account.
type limitResetsResponse struct {
	Accounts []quota.AccountResets `json:"accounts"`
}

// useLimitResetRequest names the account, the reset (empty lets the provider
// choose), and the attempt, which a retry repeats.
type useLimitResetRequest struct {
	Provider  string `json:"provider"`
	AccountID string `json:"accountId"`
	ResetID   string `json:"resetId"`
	AttemptID string `json:"attemptId"`
}

// useLimitResetResponse is the provider's answer and the resets left.
type useLimitResetResponse struct {
	Outcome  service.LimitResetOutcome `json:"outcome"`
	Accounts []quota.AccountResets     `json:"accounts"`
}

// registerRoutes mounts the limit-reset route on mux.
func (l *limitResetRoutes) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/agent-limit-resets", l.handle)
}

// handle answers GET with the resets and POST by using one, both for
// administrators only. A GET accepts an answer up to an hour old, which suits
// the sidebar's background check; ?fresh=true asks for a current one.
func (l *limitResetRoutes) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		coretransport.SendErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !l.config.requireAdmin(w, r) {
		return
	}
	if l.quota == nil {
		coretransport.SendErr(w, http.StatusServiceUnavailable, "limit resets unavailable")
		return
	}
	if r.Method == http.MethodPost {
		l.use(w, r)
		return
	}
	if r.URL.Query().Get("fresh") == "true" {
		l.quota.Refresh(r.Context())
	} else {
		l.quota.RefreshResets(r.Context())
	}
	coretransport.SendJSON(w, http.StatusOK, limitResetsResponse{Accounts: l.quota.Resets()})
}

// use asks the provider to use the reset the request names.
func (l *limitResetRoutes) use(w http.ResponseWriter, r *http.Request) {
	var input useLimitResetRequest
	if err := readJSONBody(r, &input); err != nil {
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
		return
	}
	input.AttemptID = strings.TrimSpace(input.AttemptID)
	if input.Provider == "" || input.AttemptID == "" || len(input.AttemptID) > harness.LimitResetAttemptIDLimit {
		coretransport.SendErr(w, http.StatusBadRequest, "provider and attemptId are required")
		return
	}
	outcome, err := l.quota.UseReset(r.Context(), service.ProviderID(input.Provider), input.AccountID,
		service.LimitResetRequest{ResetID: input.ResetID, AttemptID: input.AttemptID})
	if err != nil {
		sendLimitResetError(w, err)
		return
	}
	coretransport.SendJSON(w, http.StatusOK, useLimitResetResponse{Outcome: outcome, Accounts: l.quota.Resets()})
}

// sendLimitResetError answers a reset that failed: 400 for a harness without
// resets, 404 for an unknown account, 409 for an account that is in use or
// signed out, and 502 when the provider could not confirm the reset. The
// provider's own words stay in the server log.
func sendLimitResetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, service.ErrLimitResetsUnsupported):
		coretransport.SendErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, auth.ErrAccountNotFound):
		coretransport.SendErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, service.ErrLimitResetBusy), errors.Is(err, adapter.ErrNotSignedIn):
		coretransport.SendErr(w, http.StatusConflict, err.Error())
	default:
		log.Printf("limit reset: %v", err)
		coretransport.SendErr(w, http.StatusBadGateway,
			"the provider did not confirm the reset; try again to repeat the same request")
	}
}
