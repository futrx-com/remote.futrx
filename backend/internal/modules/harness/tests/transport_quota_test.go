package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
)

// transportQuota is a quota service that counts its calls and refuses a View
// before a Refresh.
type transportQuota struct {
	accounts  []quota.AccountView
	refreshes int
	views     int

	resets         []quota.AccountResets
	resetRefreshes int
	used           []string
	outcome        service.LimitResetOutcome
	useErr         error
}

// Refresh counts the call.
func (s *transportQuota) Refresh(context.Context) {
	s.refreshes++
}

// RefreshResets counts the call.
func (s *transportQuota) RefreshResets(context.Context) {
	s.resetRefreshes++
}

// Resets returns the resets.
func (s *transportQuota) Resets() []quota.AccountResets {
	return s.resets
}

// UseReset keeps the request and answers with the outcome the test set.
func (s *transportQuota) UseReset(_ context.Context, provider service.ProviderID, accountID string, request service.LimitResetRequest) (service.LimitResetOutcome, error) {
	s.used = append(s.used, string(provider)+"/"+accountID+"/"+request.ResetID+"/"+request.AttemptID)
	return s.outcome, s.useErr
}

// View returns the readings.
func (s *transportQuota) View() []quota.AccountView {
	if s.refreshes == 0 {
		panic("View before Refresh")
	}
	s.views++
	return s.accounts
}

func TestTransportQuotaResponseAndGuards(t *testing.T) {
	member := &coreaccess.Caller{Email: "member@example.com", Sub: "google-member"}
	zero := 0.0
	for _, test := range []struct {
		name     string
		method   string
		quota    *transportQuota
		disabled bool
		caller   *coreaccess.Caller
		status   int
		body     string
	}{
		{"nil service", http.MethodGet, nil, false, nil, 200, `{"accounts":[]}`},
		{"method before availability", http.MethodPost, nil, false, nil, 405, `{"error":"method not allowed"}`},
		{"authentication disabled", http.MethodGet, &transportQuota{}, true, nil, 200, `{"accounts":[]}`},
		{"nobody signed in", http.MethodGet, &transportQuota{}, false, nil, 401, `{"error":"authentication required"}`},
		{"nil readings", http.MethodGet, &transportQuota{}, false, member, 200, `{"accounts":[]}`},
		{"saved account, host login and failed read", http.MethodGet, &transportQuota{accounts: []quota.AccountView{
			{AccountQuota: quota.AccountQuota{Provider: "codex", Session: &service.Quota{Window: service.QuotaWindowSession, UsedPercent: &zero, MeasuredAt: 123}}},
			{AccountQuota: quota.AccountQuota{Provider: "codex", AccountID: "work", Weekly: &service.Quota{Window: service.QuotaWindowWeekly, Status: "allowed", MeasuredAt: 456}}},
			{AccountQuota: quota.AccountQuota{Provider: "codex", AccountID: "spare"}, Error: "sign-in expired"},
		}}, false, member, 200, `{"accounts":[` +
			`{"provider":"codex","session":{"window":"session","usedPercent":0,"measuredAt":123}},` +
			`{"provider":"codex","accountId":"work","weekly":{"window":"weekly","status":"allowed","measuredAt":456}},` +
			`{"provider":"codex","accountId":"spare","error":"sign-in expired"}]}`},
		{"reported window without auth", http.MethodGet, &transportQuota{accounts: []quota.AccountView{{
			AccountQuota: quota.AccountQuota{Provider: "claude", AccountID: "work", Weekly: &service.Quota{Window: service.QuotaWindowWeekly, Status: "allowed", MeasuredAt: 456}},
		}}}, true, nil, 200, `{"accounts":[{"provider":"claude","accountId":"work","weekly":{"window":"weekly","status":"allowed","measuredAt":456}}]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			services := transport.Services{}
			if test.quota != nil {
				services.Quota = test.quota
			}
			mux := http.NewServeMux()
			transport.New(services, transport.Config{AuthenticationDisabled: test.disabled}).RegisterRoutes(mux)
			request := httptest.NewRequest(test.method, "/api/agent-quota", nil)
			if test.caller != nil {
				request = request.WithContext(coretransport.WithCaller(request.Context(), *test.caller))
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != test.status || response.Body.String() != test.body+"\n" {
				t.Fatalf("response = %d %s; want %d %s", response.Code, response.Body, test.status, test.body)
			}
			if response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type = %q", response.Header().Get("Content-Type"))
			}
			if response.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("cache control = %q", response.Header().Get("Cache-Control"))
			}
			if test.quota != nil {
				// Only a caller allowed to see the plans may make the service
				// ask the providers again.
				want := 0
				if test.status == http.StatusOK {
					want = 1
				}
				if test.quota.refreshes != want || test.quota.views != want {
					t.Fatalf("Refresh calls = %d, View calls = %d; want %d each", test.quota.refreshes, test.quota.views, want)
				}
			}
		})
	}
}
