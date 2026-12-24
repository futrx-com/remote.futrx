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
	queries   []quota.HistoryQuery
}

// Refresh counts the call.
func (s *transportQuota) Refresh(context.Context) {
	s.refreshes++
}

// View returns the readings.
func (s *transportQuota) View() []quota.AccountView {
	if s.refreshes == 0 {
		panic("View before Refresh")
	}
	s.views++
	return s.accounts
}

// History remembers the query and refuses an inverted window.
func (s *transportQuota) History(_ context.Context, query quota.HistoryQuery, _ quota.AccountFilter) (quota.HistoryPage, error) {
	s.queries = append(s.queries, query)
	if query.To != 0 && query.From > query.To {
		return quota.HistoryPage{}, quota.ErrInvalidHistoryQuery
	}
	return quota.HistoryPage{Readings: []quota.QuotaReading{}}, nil
}

func TestTransportQuotaHistoryReadsItsQueryAndAsksNoProvider(t *testing.T) {
	member := &coreaccess.Caller{Email: "member@example.com"}
	for _, test := range []struct {
		name, method, query string
		caller              *coreaccess.Caller
		status              int
	}{
		{"filters", http.MethodGet, "?provider=codex&accountId=work&runId=r1&from=5&to=9&limit=3&cursor=6", member, 200},
		{"nobody signed in", http.MethodGet, "", nil, 401},
		{"method", http.MethodPost, "", member, 405},
		{"bad time", http.MethodGet, "?from=yesterday", member, 400},
		{"negative limit", http.MethodGet, "?limit=-1", member, 400},
		{"inverted window", http.MethodGet, "?from=9&to=5", member, 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := &transportQuota{}
			mux := http.NewServeMux()
			transport.New(transport.Services{Quota: service}, transport.Config{}).RegisterRoutes(mux)
			request := httptest.NewRequest(test.method, "/api/agent-quota/history"+test.query, nil)
			if test.caller != nil {
				request = request.WithContext(coretransport.WithCaller(request.Context(), *test.caller))
			}
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)
			if response.Code != test.status {
				t.Fatalf("status = %d %s; want %d", response.Code, response.Body, test.status)
			}
			if service.refreshes != 0 {
				t.Fatal("reading the history asked the providers")
			}
			if test.status != 200 {
				return
			}
			want := quota.HistoryQuery{Provider: "codex", AccountID: "work", RunID: "r1", From: 5, To: 9, Limit: 3, Cursor: "6"}
			if len(service.queries) != 1 || service.queries[0] != want || response.Body.String() != "{\"readings\":[]}\n" {
				t.Fatalf("queries = %+v, body = %s", service.queries, response.Body)
			}
		})
	}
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
