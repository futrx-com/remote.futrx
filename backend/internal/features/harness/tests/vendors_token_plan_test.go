package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// TestMiniMaxTokenPlanQuota checks the reader of a MiniMax Token Plan key's
// limits: the general coding row's remaining percentages become the used
// session and weekly windows, ahead of a MiniMax-M row and media buckets; a
// key that is not a Token Plan key has none and is never sent; and a key
// MiniMax rejects, by status or by its business code, is rejected.
func TestMiniMaxTokenPlanQuota(t *testing.T) {
	var body string
	var status int
	var authorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	read := vendors.TokenPlanQuota(server.URL)

	status = http.StatusOK
	body = `{"base_resp":{"status_code":0},"model_remains":[
		{"model_name":"image-01","current_interval_remaining_percent":5},
		{"model_name":"MiniMax-M4","current_interval_remaining_percent":90},
		{"model_name":"general","current_interval_remaining_percent":75,"current_weekly_remaining_percent":40,"end_time":1797100000000,"weekly_end_time":1797500000000}]}`
	windows, err := read(context.Background(), "sk-cp-plan")
	if err != nil || len(windows) != 2 || authorization != "Bearer sk-cp-plan" {
		t.Fatalf("read = %+v, %v (Authorization %q)", windows, err, authorization)
	}
	if windows[0].Window != service.QuotaWindowSession || *windows[0].UsedPercent != 25 || windows[0].ResetsAt != 1797100000 ||
		windows[1].Window != service.QuotaWindowWeekly || *windows[1].UsedPercent != 60 || windows[1].ResetsAt != 1797500000 {
		t.Fatalf("windows = %+v", windows)
	}

	authorization = ""
	if windows, err := read(context.Background(), "sk-paygo"); windows != nil || err != nil || authorization != "" {
		t.Fatalf("read(pay-as-you-go key) = %+v, %v; sent %q", windows, err, authorization)
	}
	status = http.StatusUnauthorized
	if _, err := read(context.Background(), "sk-cp-bad"); !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("read(401) = %v", err)
	}
	status, body = http.StatusOK, `{"base_resp":{"status_code":1004}}`
	if _, err := read(context.Background(), "sk-cp-bad"); !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("read(code 1004) = %v", err)
	}
	status, body = http.StatusBadGateway, ``
	if _, err := read(context.Background(), "sk-cp-plan"); !errors.Is(err, vendors.ErrTokenPlanUnavailable) {
		t.Fatalf("read(502) = %v", err)
	}
}
