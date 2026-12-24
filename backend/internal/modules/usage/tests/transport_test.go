package tests

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage/transport"
)

// Callers the auth middleware would attach to a request.
var (
	adminCaller  = coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	memberCaller = coreaccess.Caller{Email: "member@example.com"}
)

// newTestHandler serves repo.
func newTestHandler(repo *fakeRepository) *transport.Handler {
	return transport.New(service.New(repo, testProjects(), fakeChats{}))
}

// serveUsage sends one request from an administrator through the handler's
// routes.
func serveUsage(handler *transport.Handler, method, target, body string) *httptest.ResponseRecorder {
	return serveAs(handler, &adminCaller, method, target, body)
}

// serveAs sends one request from caller, or from nobody when caller is nil,
// through the handler's routes.
func serveAs(handler *transport.Handler, caller *coreaccess.Caller, method, target, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	handler.RegisterRoutes(mux)
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	if caller != nil {
		request = request.WithContext(coretransport.WithCaller(request.Context(), *caller))
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

// decodeBody decodes a JSON response into value.
func decodeBody(t *testing.T, recorder *httptest.ResponseRecorder, value any) {
	t.Helper()
	if err := json.Unmarshal(recorder.Body.Bytes(), value); err != nil {
		t.Fatalf("decode %s: %v", recorder.Body, err)
	}
}

func TestUsageSummaryParsesQuery(t *testing.T) {
	repo := newFakeRepository(
		usage.Record{At: 1500, ProjectID: "abcd1234", ChatID: "in", Provider: "claude"},
		usage.Record{At: 1500, ProjectID: "other", ChatID: "other-project", Provider: "claude"},
		usage.Record{At: 2500, ProjectID: "abcd1234", ChatID: "late", Provider: "claude"},
	)
	recorder := serveUsage(newTestHandler(repo), http.MethodGet,
		"/api/usage/summary?from=1000&to=2000&groupBy=provider&projectId=abcd1234", "")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	var summary service.Summary
	decodeBody(t, recorder, &summary)
	if summary.From != 1000 || summary.To != 2000 {
		t.Fatalf("window = %d..%d", summary.From, summary.To)
	}
	if summary.GroupBy != usage.GroupByProvider {
		t.Fatalf("groupBy = %q", summary.GroupBy)
	}
	if summary.Totals.Runs != 1 {
		t.Fatalf("runs = %d, want only the project's run inside the window", summary.Totals.Runs)
	}
}

func TestUsageSummaryRejectsBadInput(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		method    string
		caller    *coreaccess.Caller
		signedOut bool
		status    int
	}{
		{name: "non numeric from", url: "/api/usage/summary?from=yesterday", status: http.StatusBadRequest},
		{name: "negative to", url: "/api/usage/summary?to=-5", status: http.StatusBadRequest},
		{name: "method not allowed", url: "/api/usage/summary", method: http.MethodPost, status: http.StatusMethodNotAllowed},
		{name: "forbidden project", url: "/api/usage/summary?projectId=bbbb2222", caller: &memberCaller, status: http.StatusForbidden},
		{name: "inverted window", url: "/api/usage/summary?from=9&to=1", status: http.StatusBadRequest},
		{name: "not signed in", url: "/api/usage/summary", signedOut: true, status: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			method := test.method
			if method == "" {
				method = http.MethodGet
			}
			caller := &adminCaller
			if test.caller != nil {
				caller = test.caller
			}
			if test.signedOut {
				caller = nil
			}
			handler := transport.New(service.New(testLedger(), testProjects(), nil))
			recorder := serveAs(handler, caller, method, test.url, "")
			if recorder.Code != test.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, test.status, recorder.Body)
			}
		})
	}
}

func TestUsageRecordsAlwaysReturnsAnArray(t *testing.T) {
	recorder := serveUsage(newTestHandler(newFakeRepository()), http.MethodGet, "/api/usage/records?chatId=abcd&limit=25", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	if !strings.Contains(recorder.Body.String(), `"records":[]`) {
		t.Fatalf("records must serialize as [] not null: %s", recorder.Body)
	}
}

func TestUsageRecordsParsesQuery(t *testing.T) {
	repo := newFakeRepository(
		usage.Record{At: ms(1, 9), ChatID: "abcd"},
		usage.Record{At: ms(1, 10), ChatID: "abcd"},
		usage.Record{At: ms(1, 11), ChatID: "abcd"},
		usage.Record{At: ms(1, 12), ChatID: "other"},
	)
	recorder := serveUsage(newTestHandler(repo), http.MethodGet, "/api/usage/records?from=1&chatId=abcd&limit=2", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	var page service.RecordPage
	decodeBody(t, recorder, &page)
	if len(page.Records) != 2 || page.NextCursor != "2" {
		t.Fatalf("page = %+v, want two records and cursor 2", page)
	}
	for _, record := range page.Records {
		if record.ChatID != "abcd" {
			t.Fatalf("unexpected chat in page: %+v", record)
		}
	}

	if recorder := serveUsage(newTestHandler(repo), http.MethodGet, "/api/usage/records?limit=-1", ""); recorder.Code != http.StatusBadRequest {
		t.Fatalf("negative limit status = %d, want 400", recorder.Code)
	}
}

func TestUsagePricesAndRebuild(t *testing.T) {
	repo := newFakeRepository()
	handler := transport.New(service.New(repo, testProjects(), fakeChats{
		metas: []chat.Meta{{ID: "c1", Provider: chat.ProviderClaude}},
		events: map[chat.ID][]chat.Event{"c1": {
			{Seq: 1, T: ms(1, 9), Type: "complete", Usage: json.RawMessage(`{"input_tokens":1,"total_cost_usd":0.1}`)},
		}},
	}))

	recorder := serveUsage(handler, http.MethodPut, "/api/admin/usage/prices",
		`{"currency":"USD","models":[{"match":"x","inputPerMTok":1,"outputPerMTok":2}]}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	if len(repo.prices.Models) != 1 || repo.prices.Models[0].Match != "x" {
		t.Fatalf("saved prices = %+v", repo.prices)
	}

	recorder = serveUsage(handler, http.MethodGet, "/api/admin/usage/prices", "")
	var table usage.PriceTable
	decodeBody(t, recorder, &table)
	if recorder.Code != http.StatusOK || len(table.Models) != 1 {
		t.Fatalf("status = %d, table = %+v", recorder.Code, table)
	}

	if recorder := serveUsage(handler, http.MethodPut, "/api/admin/usage/prices", "not json"); recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
	if recorder := serveUsage(handler, http.MethodDelete, "/api/admin/usage/prices", ""); recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}

	recorder = serveUsage(handler, http.MethodPost, "/api/admin/usage/rebuild", "")
	var result service.RebuildResult
	decodeBody(t, recorder, &result)
	if recorder.Code != http.StatusOK || result.Records != 1 {
		t.Fatalf("status = %d, result = %+v", recorder.Code, result)
	}

	if recorder := serveUsage(handler, http.MethodGet, "/api/admin/usage/rebuild", ""); recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}

func TestUsageAdminRoutesRequireAnAdministrator(t *testing.T) {
	for _, test := range []struct {
		name    string
		caller  *coreaccess.Caller
		status  int
		message string
	}{
		{"member", &memberCaller, http.StatusForbidden, "administrator access required"},
		{"not signed in", nil, http.StatusUnauthorized, "authentication required"},
		{"administrator", &adminCaller, http.StatusOK, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler := transport.New(service.New(newFakeRepository(), testProjects(), fakeChats{}))
			for _, route := range []struct{ method, path string }{
				{http.MethodGet, "/api/admin/usage/prices"},
				{http.MethodPost, "/api/admin/usage/rebuild"},
			} {
				recorder := serveAs(handler, test.caller, route.method, route.path, "")
				if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.message) {
					t.Fatalf("%s %s = %d %s, want %d %q", route.method, route.path, recorder.Code, recorder.Body, test.status, test.message)
				}
			}
		})
	}
}

func TestUsageMemberSeesOnlyTheirOwnRecords(t *testing.T) {
	handler := transport.New(service.New(testLedger(), testProjects(), nil))
	recorder := serveAs(handler, &memberCaller, http.MethodGet, "/api/usage/summary?from=1&to="+itoa(ms(4, 0)), "")
	var summary service.Summary
	decodeBody(t, recorder, &summary)
	if recorder.Code != http.StatusOK || summary.Totals.Runs != 3 {
		t.Fatalf("status = %d, runs = %d, want the member's 3 runs", recorder.Code, summary.Totals.Runs)
	}
}

func TestUsageProjectSummaryGroupsByModel(t *testing.T) {
	handler := newTestHandler(testLedger())
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/projects/aaaa1111/usage?from=1&to="+itoa(ms(4, 0)), nil)
	request = request.WithContext(coretransport.WithCaller(request.Context(), adminCaller))
	handler.HandleProjectSummary(recorder, request, "aaaa1111")

	var summary service.Summary
	decodeBody(t, recorder, &summary)
	if recorder.Code != http.StatusOK || summary.GroupBy != usage.GroupByModel || summary.Totals.Runs != 2 {
		t.Fatalf("status = %d, summary = %+v", recorder.Code, summary)
	}
}

func TestUsageHandlerWithoutServiceIsUnavailable(t *testing.T) {
	recorder := serveUsage(transport.New(nil), http.MethodGet, "/api/usage/summary", "")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", recorder.Code)
	}
}

func TestUsageProjectSummaryRequiresACaller(t *testing.T) {
	recorder := httptest.NewRecorder()
	newTestHandler(testLedger()).HandleProjectSummary(recorder, httptest.NewRequest(http.MethodGet, "/api/projects/aaaa1111/usage", nil), "aaaa1111")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}
}

func TestUsageProjectSummaryRejectsBadRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		method  string
		target  string
		project string
		caller  coreaccess.Caller
		status  int
	}{
		{"wrong method", http.MethodPost, "/api/projects/aaaa1111/usage", "aaaa1111", adminCaller, http.StatusMethodNotAllowed},
		{"bad window", http.MethodGet, "/api/projects/aaaa1111/usage?from=yesterday", "aaaa1111", adminCaller, http.StatusBadRequest},
		{"project the member cannot see", http.MethodGet, "/api/projects/bbbb2222/usage", "bbbb2222", memberCaller, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, tc.target, nil)
			request = request.WithContext(coretransport.WithCaller(request.Context(), tc.caller))
			recorder := httptest.NewRecorder()
			transport.New(service.New(testLedger(), testProjects(), nil)).HandleProjectSummary(recorder, request, tc.project)
			if recorder.Code != tc.status {
				t.Fatalf("status = %d %s, want %d", recorder.Code, recorder.Body, tc.status)
			}
		})
	}

	var missing *transport.Handler
	recorder := httptest.NewRecorder()
	missing.HandleProjectSummary(recorder, httptest.NewRequest(http.MethodGet, "/api/projects/aaaa1111/usage", nil), "aaaa1111")
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("without a handler status = %d, want 503", recorder.Code)
	}
}

func TestUsageRecordRunIDFilterHonorsVisibility(t *testing.T) {
	handler := newTestHandler(newFakeRepository(
		usage.Record{At: 1500, ProjectID: "aaaa1111", ChatID: "abcd", RunID: "one"},
		usage.Record{At: 1501, ProjectID: "aaaa1111", ChatID: "abcd", RunID: "two"},
		usage.Record{At: 1502, ProjectID: "bbbb2222", ChatID: "hidden", RunID: "one"},
	))
	recorder := serveAs(handler, &memberCaller, http.MethodGet, "/api/usage/records?from=1000&to=2000&runId=one", "")
	var page service.RecordPage
	decodeBody(t, recorder, &page)
	if len(page.Records) != 1 || page.Records[0].ChatID != "abcd" || page.Records[0].RunID != "one" {
		t.Fatal(page)
	}
}

func TestTaskSummaryCountsRelatedWorkOnceAndKeepsMissingValues(t *testing.T) {
	handler := newTestHandler(newFakeRepository(
		usage.Record{At: 1, ProjectID: "aaaa1111", RunID: "a", Provider: "codex", AccountID: "one", ReasoningEffort: "high", ServiceTier: "fast", Kind: "prompt", OutputTokens: 5, ReasoningTokens: 2, CreditsUsed: cost(2)},
		usage.Record{At: 2, ProjectID: "aaaa1111", RunID: "b", Kind: "prompt", Status: "interrupted", Partial: true, TokensReported: true, CreditsUsed: cost(0)},
		usage.Record{At: 3, ProjectID: "aaaa1111", ParentRunID: "a", RunID: "child", Kind: "subagent", InputTokens: 4},
		usage.Record{At: 4, ProjectID: "aaaa1111", ParentRunID: "a", RunID: "retry", Kind: "retry", Status: "failed", Partial: true},
		usage.Record{At: 5, ProjectID: "bbbb2222", ParentRunID: "a", RunID: "other", InputTokens: 500},
		usage.Record{At: 6, ProjectID: "aaaa1111", RunID: "unrelated", InputTokens: 600},
	))
	base := "?from=1&to=10&runId=a&runId=a&runId=child&runId=b&subscriptionUsd=20&includedCredits=100"
	for _, group := range []string{"turn", "account", "effort", "tier", "kind", "status"} {
		response := serveAs(handler, &memberCaller, http.MethodGet, "/api/usage/summary"+base+"&groupBy="+group, "")
		var summary service.Summary
		decodeBody(t, response, &summary)
		got := summary.Totals
		if string(summary.GroupBy) != group || got.Runs != 4 || got.TotalTokens != 9 || got.ReasoningTokens != 2 ||
			got.MissingTokenRuns != 1 || got.CreditsUsed == nil || *got.CreditsUsed != 2 || got.MissingCreditRuns != 2 ||
			got.EstimatedSubscriptionUSD == nil || *got.EstimatedSubscriptionUSD != .4 || got.CostUSD != 0 ||
			got.InterruptedRuns != 1 || got.FailedRuns != 1 || got.PartialRuns != 2 {
			t.Fatalf("%s: %+v", group, summary)
		}
	}
	var page service.RecordPage
	decodeBody(t, serveAs(handler, &memberCaller, "GET", "/api/usage/records"+base, ""), &page)
	if len(page.Records) != 4 || page.Records[2].EstimatedSubscriptionUSD == nil || *page.Records[2].EstimatedSubscriptionUSD != 0 || page.Records[1].EstimatedSubscriptionUSD != nil {
		t.Fatalf("%+v", page)
	}
	for _, params := range []string{"includedCredits=100", "subscriptionUsd=NaN&includedCredits=100", "subscriptionUsd=20&includedCredits=0"} {
		if response := serveUsage(handler, "GET", "/api/usage/records?"+params, ""); response.Code != 400 {
			t.Errorf("%s => %d", params, response.Code)
		}
	}
}
