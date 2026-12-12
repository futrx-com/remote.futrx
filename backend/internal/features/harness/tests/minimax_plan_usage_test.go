package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

func TestMinimaxMiniMaxReadsEachSavedKeyAndOnlyTheCodingBucket(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.accounts = &minimaxAccountStore{set: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: json.RawMessage(`"sk-cp-one"`)},
			{ID: "two", Label: "Two", Credential: json.RawMessage(`"sk-cp-two"`)},
		},
	}}
	env.api.serveTokenPlan(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/token_plan/remains" {
			t.Errorf("path = %q", r.URL.Path)
		}
		var remaining int
		switch r.Header.Get("Authorization") {
		case "Bearer sk-cp-one":
			remaining = 80
		case "Bearer sk-cp-two":
			remaining = 25
		default:
			t.Errorf("unexpected authorization header")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"base_resp": map[string]any{"status_code": 0},
			"model_remains": []map[string]any{
				{"model_name": "image-01", "current_interval_remaining_percent": 1},
				{"model_name": "MiniMax-M*", "current_interval_remaining_percent": remaining,
					"current_weekly_remaining_percent": 60, "end_time": 1_800_000_000_000, "weekly_end_time": 1_800_300_000_000},
			},
		})
	})
	got := env.provider().(service.PlanUsageReader).ReadPlanUsage(context.Background())
	if len(got) != 2 || got[0].AccountID != "one" || got[1].AccountID != "two" {
		t.Fatalf("account readings = %#v", got)
	}
	for i, expected := range []float64{20, 75} {
		if got[i].Err != nil || len(got[i].Windows) != 2 {
			t.Fatalf("account %d = %#v", i, got[i])
		}
		if got[i].Windows[0].UsedPercent == nil || *got[i].Windows[0].UsedPercent != expected ||
			got[i].Windows[0].ResetsAt != 1_800_000_000 || got[i].Windows[1].ResetsAt != 1_800_300_000 {
			t.Fatalf("account %d windows = %#v", i, got[i].Windows)
		}
	}
}

func TestMinimaxMiniMaxUsesExplicitPercentagesAndOnlyReportedWindows(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = "sk-cp-key"
	env.api.serveTokenPlan(minimaxJSON(`{"base_resp":{"status_code":0},"model_remains":[` +
		`{"model_name":"general","current_interval_total_count":1500,"current_interval_usage_count":1497,"current_interval_remaining_percent":0,"remains_time":60000}]}`))
	provider := env.provider()
	before := time.Now().Unix()
	usage := provider.(service.PlanUsageReader).ReadPlanUsage(context.Background())
	after := time.Now().Unix()
	if len(usage) != 1 || usage[0].Err != nil {
		t.Fatalf("usage = %#v", usage)
	}
	windows := usage[0].Windows
	if len(windows) != 1 || windows[0].UsedPercent == nil || *windows[0].UsedPercent != 100 ||
		windows[0].ResetsAt < before+60 || windows[0].ResetsAt > after+60 {
		t.Fatalf("windows = %#v", windows)
	}
	if windows[0].Window != service.QuotaWindowSession {
		t.Fatalf("window = %q", windows[0].Window)
	}

	env.api.serveTokenPlan(minimaxJSON(`{"base_resp":{"status_code":0},"model_remains":[{"model_name":"general","current_interval_total_count":1500}]}`))
	if usage := provider.(service.PlanUsageReader).ReadPlanUsage(context.Background()); len(usage) != 1 || usage[0].Err == nil || len(usage[0].Windows) != 0 {
		t.Fatalf("count-only response was presented as a percentage: %#v", usage)
	}
}

func TestMinimaxMiniMaxLegacyKeyAndAPIError(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = "sk-cp-old"
	env.api.serveTokenPlan(minimaxRespond(http.StatusUnauthorized, `{"secret":"do not expose"}`))
	got := env.provider().(service.PlanUsageReader).ReadPlanUsage(context.Background())
	if len(got) != 1 || got[0].AccountID != "" || !errors.Is(got[0].Err, auth.ErrAPIKeyRejected) {
		t.Fatalf("legacy reading = %#v", got)
	}
	if strings.Contains(got[0].Err.Error(), "do not expose") || len(got[0].Windows) != 0 {
		t.Fatal("provider response leaked into quota output")
	}
}
