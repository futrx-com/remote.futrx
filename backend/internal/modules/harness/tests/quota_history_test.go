package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
)

// quotaEveryone lets the caller see every account.
func quotaEveryone(string, string) (bool, error) { return true, nil }

// quotaOpen opens the quota service over dir.
func quotaOpen(t *testing.T, dir string) *quota.Service {
	t.Helper()
	svc, err := quota.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// quotaHistory reads one page, failing the test on an error.
func quotaHistory(t *testing.T, svc *quota.Service, query quota.HistoryQuery) quota.HistoryPage {
	t.Helper()
	page, err := svc.History(context.Background(), query, quotaEveryone)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestQuotaHistoryKeepsChangedReadingsAcrossRestarts(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	svc := quotaOpen(t, dir)
	now := time.Now().UnixMilli()
	record := func(account string, window service.QuotaWindow, used float64, at int64) {
		svc.Record(ctx, service.ProviderCodex, account, service.Quota{Window: window, UsedPercent: quotaPercent(used), MeasuredAt: at})
	}
	record("work", service.QuotaWindowSession, 10, now-600_000)
	record("work", service.QuotaWindowSession, 10, now-590_000) // unchanged and recent
	record("work", service.QuotaWindowSession, 12, now-580_000)
	record("work", service.QuotaWindowSession, 12, now-200_000) // unchanged for over five minutes
	record("work", service.QuotaWindowWeekly, 3, now-100_000)
	record("home", service.QuotaWindowWeekly, 90, now-50_000)
	svc.Record(ctx, service.ProviderCodex, "work", service.Quota{Window: service.QuotaCredits, Balance: "4.5", MeasuredAt: now - 40_000})

	svc = quotaOpen(t, dir)
	page := quotaHistory(t, svc, quota.HistoryQuery{Provider: "codex", AccountID: "work"})
	var got []float64
	for i, reading := range page.Readings {
		if i > 0 && reading.MeasuredAt > page.Readings[i-1].MeasuredAt {
			t.Fatalf("not newest first: %+v", page.Readings)
		}
		if reading.Window == service.QuotaWindowSession {
			got = append(got, *reading.UsedPercent)
		}
	}
	if len(page.Readings) != 5 || len(got) != 3 || got[0] != 12 || got[1] != 12 || got[2] != 10 {
		t.Fatalf("readings = %+v", page.Readings)
	}
	if credits := page.Readings[0]; credits.Window != service.QuotaCredits || credits.Balance != "4.5" || credits.UsedPercent != nil {
		t.Fatalf("credits = %+v", credits)
	}

	first := quotaHistory(t, svc, quota.HistoryQuery{Limit: 4})
	second := quotaHistory(t, svc, quota.HistoryQuery{Limit: 4, Cursor: first.NextCursor})
	if len(first.Readings) != 4 || len(second.Readings) != 2 || second.NextCursor != "" {
		t.Fatalf("pages = %+v, %+v", first, second)
	}
	if windowed := quotaHistory(t, svc, quota.HistoryQuery{From: now - 60_000}); len(windowed.Readings) != 2 {
		t.Fatalf("window = %+v", windowed.Readings)
	}
	for _, query := range []quota.HistoryQuery{{From: 9, To: 5}, {Cursor: "x"}} {
		if _, err := svc.History(ctx, query, quotaEveryone); !errors.Is(err, quota.ErrInvalidHistoryQuery) {
			t.Fatalf("%+v: err = %v", query, err)
		}
	}
}

// Two runs share one account, so both see the other's readings: the history
// says what was known around each, never what one consumed.
func TestQuotaHistoryLinksTheReadingsAroundEachRun(t *testing.T) {
	ctx := context.Background()
	svc := quotaOpen(t, t.TempDir())
	now := time.Now().UnixMilli()
	record := func(used float64, at int64) {
		svc.Record(ctx, service.ProviderClaude, "work", service.Quota{Window: service.QuotaWindowSession, UsedPercent: quotaPercent(used), MeasuredAt: at})
	}
	// Known long before the runs, so a caller must look at when it was
	// measured.
	stale := time.UnixMilli(now).AddDate(0, 0, -45).UnixMilli()
	record(10, stale)
	endFirst := svc.WatchRun(service.ProviderClaude, "run-1")
	endSecond := svc.WatchRun(service.ProviderClaude, "run-2")
	record(15, now-20)
	endFirst(ctx, "work")
	record(30, now-10)
	endSecond(ctx, "work")

	for run, want := range map[string]float64{"run-1": 15, "run-2": 30} {
		readings := quotaHistory(t, svc, quota.HistoryQuery{RunID: run}).Readings
		if len(readings) != 2 || readings[0].Phase != "after" || *readings[0].UsedPercent != want ||
			readings[1].Phase != "before" || *readings[1].UsedPercent != 10 || readings[1].MeasuredAt != stale {
			t.Fatalf("%s = %+v", run, readings)
		}
	}
	for _, reading := range quotaHistory(t, svc, quota.HistoryQuery{}).Readings {
		if reading.RunID != "" || reading.Phase != "" {
			t.Fatalf("the timeline names a run: %+v", reading)
		}
	}
	// A run on an account that reported nothing has no readings.
	svc.WatchRun(service.ProviderClaude, "run-3")(ctx, "other")
	if readings := quotaHistory(t, svc, quota.HistoryQuery{RunID: "run-3"}).Readings; len(readings) != 0 {
		t.Fatalf("run-3 = %+v", readings)
	}
}

func TestQuotaHistoryShowsOnlyAccountsTheCallerMaySee(t *testing.T) {
	ctx := context.Background()
	svc := quotaOpen(t, t.TempDir())
	for _, account := range []string{"private", "team"} {
		end := svc.WatchRun(service.ProviderClaude, "run-"+account)
		svc.Record(ctx, service.ProviderClaude, account, service.Quota{Window: service.QuotaWindowSession, Status: "allowed", MeasuredAt: time.Now().UnixMilli()})
		end(ctx, account)
	}
	team := func(_, account string) (bool, error) { return account == "team", nil }
	for query, want := range map[quota.HistoryQuery]int{{}: 1, {RunID: "run-team"}: 1, {RunID: "run-private"}: 0, {AccountID: "private"}: 0} {
		page, err := svc.History(ctx, query, team)
		if err != nil || page.Readings == nil || len(page.Readings) != want {
			t.Fatalf("%+v = %+v, %v; want %d", query, page, err, want)
		}
	}
	refused := errors.New("policy unavailable")
	if _, err := svc.History(ctx, quota.HistoryQuery{}, func(string, string) (bool, error) { return false, refused }); !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}
}

func TestQuotaHistorySkipsABrokenLine(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, harness.QuotaHistoryDir)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := `{"provider":"codex","window":"weekly","measuredAt":5}` + "\n" + `{"provider":"co` + "\n" + `{"provider":"codex","window":"weekly","measuredAt":7}` + "\n"
	if err := os.WriteFile(filepath.Join(folder, "1970-01.jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	if page := quotaHistory(t, quotaOpen(t, dir), quota.HistoryQuery{From: 1, To: 10}); len(page.Readings) != 2 {
		t.Fatalf("readings = %+v", page.Readings)
	}
}
