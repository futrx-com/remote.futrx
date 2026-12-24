package tests

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
)

// quotaFakeReader answers every read with the answer the test set, optionally
// holding each read until the test releases it.
type quotaFakeReader struct {
	provider service.ProviderID
	mu       sync.Mutex
	answer   []service.AccountPlanUsage
	reads    atomic.Int32
	started  chan struct{}
	release  chan struct{}
}

func (r *quotaFakeReader) ID() service.ProviderID { return r.provider }

func (r *quotaFakeReader) ReadPlanUsage(ctx context.Context) []service.AccountPlanUsage {
	r.reads.Add(1)
	if r.started != nil {
		r.started <- struct{}{}
	}
	if r.release != nil {
		<-r.release
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.answer
}

func (r *quotaFakeReader) set(answer ...service.AccountPlanUsage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answer = answer
}

// quotaUsedWindow returns a measured window used to the given percentage.
func quotaUsedWindow(window service.QuotaWindow, used float64) service.Quota {
	return service.Quota{Window: window, UsedPercent: quotaPercent(used), MeasuredAt: 1}
}

// quotaWindowsOf summarizes the view as provider/account → window=percent.
func quotaWindowsOf(view []quota.AccountView) map[string][]string {
	out := map[string][]string{}
	for _, account := range view {
		key := account.Provider + "/" + account.AccountID
		out[key] = []string{}
		for _, window := range []*service.Quota{account.Session, account.Weekly} {
			if window != nil {
				out[key] = append(out[key], string(window.Window)+"="+strconv.FormatFloat(*window.UsedPercent, 'f', -1, 64))
			}
		}
		if account.Error != "" {
			out[key] = append(out[key], "error="+account.Error)
		}
	}
	return out
}

func TestQuotaRefreshReadsEveryAccountAndReplacesItsWindows(t *testing.T) {
	store := &quotaMemoryStore{}
	codex := &quotaFakeReader{provider: service.ProviderCodex}
	codex.set(
		service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{
			quotaUsedWindow(service.QuotaWindowSession, 40), quotaUsedWindow(service.QuotaWindowWeekly, 12),
		}},
		service.AccountPlanUsage{AccountID: "personal", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 70)}},
	)
	now := time.Unix(1_000, 0)
	svc := quota.NewWithClock(context.Background(), store, func() time.Time { return now }, codex)

	svc.Refresh(context.Background())
	want := map[string][]string{
		"codex/personal": {"weekly=70"},
		"codex/work":     {"session=40", "weekly=12"},
	}
	if got := quotaWindowsOf(svc.View()); !reflect.DeepEqual(got, want) {
		t.Fatalf("view = %v; want %v", got, want)
	}
	if len(store.readings) != 2 {
		t.Fatalf("persisted readings = %+v", store.readings)
	}

	// A live answer is the whole plan: a window it no longer reports is no
	// longer in effect, and an account without windows has nothing to show.
	codex.set(
		service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowSession, 55)}},
		service.AccountPlanUsage{AccountID: "personal"},
	)
	now = now.Add(quota.RefreshInterval)
	svc.Refresh(context.Background())
	want = map[string][]string{"codex/work": {"session=55"}}
	if got := quotaWindowsOf(svc.View()); !reflect.DeepEqual(got, want) {
		t.Fatalf("view after second read = %v; want %v", got, want)
	}
}

func TestQuotaRefreshSharesOneAnswerWithinTheInterval(t *testing.T) {
	codex := &quotaFakeReader{provider: service.ProviderCodex}
	now := time.Unix(1_000, 0)
	svc := quota.NewWithClock(context.Background(), nil, func() time.Time { return now }, codex)

	svc.Refresh(context.Background())
	now = now.Add(quota.RefreshInterval - time.Second)
	svc.Refresh(context.Background())
	if reads := codex.reads.Load(); reads != 1 {
		t.Fatalf("reads within the interval = %d; want 1", reads)
	}
	now = now.Add(time.Second)
	svc.Refresh(context.Background())
	if reads := codex.reads.Load(); reads != 2 {
		t.Fatalf("reads after the interval = %d; want 2", reads)
	}
}

func TestQuotaRefreshSharesAReadInProgress(t *testing.T) {
	codex := &quotaFakeReader{
		provider: service.ProviderCodex, started: make(chan struct{}, 2), release: make(chan struct{}),
	}
	codex.set(service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowSession, 40)}})
	svc := quota.New(context.Background(), nil, codex)

	var callers sync.WaitGroup
	for range 3 {
		callers.Add(1)
		go func() {
			defer callers.Done()
			svc.Refresh(context.Background())
		}()
	}
	<-codex.started
	close(codex.release)
	callers.Wait()
	if reads := codex.reads.Load(); reads != 1 {
		t.Fatalf("reads = %d; want one read shared by every caller", reads)
	}
	if got := quotaWindowsOf(svc.View()); !reflect.DeepEqual(got, map[string][]string{"codex/work": {"session=40"}}) {
		t.Fatalf("view = %v", got)
	}
}

// A caller that stops waiting must not cancel the read everyone else shares:
// the answer still lands for the next request.
func TestQuotaRefreshOutlivesACallerThatStopsWaiting(t *testing.T) {
	codex := &quotaFakeReader{
		provider: service.ProviderCodex, started: make(chan struct{}, 1), release: make(chan struct{}),
	}
	codex.set(service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 30)}})
	svc := quota.New(context.Background(), nil, codex)

	ctx, cancel := context.WithCancel(context.Background())
	returned := make(chan struct{})
	go func() {
		svc.Refresh(ctx)
		close(returned)
	}()
	<-codex.started
	cancel()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("Refresh kept a caller whose context ended")
	}
	close(codex.release)

	deadline := time.After(5 * time.Second)
	for len(svc.View()) == 0 {
		select {
		case <-deadline:
			t.Fatal("the shared read never recorded its answer")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// A failed read explains itself without throwing away the last good windows,
// and the next good read clears the explanation.
func TestQuotaRefreshKeepsWindowsThroughAFailedRead(t *testing.T) {
	claude := &quotaFakeReader{provider: service.ProviderClaude}
	now := time.Unix(1_000, 0)
	svc := quota.NewWithClock(context.Background(), nil, func() time.Time { return now }, claude)
	read := func(answer ...service.AccountPlanUsage) map[string][]string {
		t.Helper()
		claude.set(answer...)
		now = now.Add(quota.RefreshInterval)
		svc.Refresh(context.Background())
		return quotaWindowsOf(svc.View())
	}

	good := service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowSession, 20)}}
	read(good)
	failed := service.AccountPlanUsage{AccountID: "work", Err: errors.New("sign-in\n  expired")}
	if got, want := read(failed), map[string][]string{"claude/work": {"session=20", "error=sign-in expired"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after failed read = %v; want %v", got, want)
	}
	unread := service.AccountPlanUsage{AccountID: "new", Err: errors.New("offline")}
	if got, want := read(good, unread), map[string][]string{
		"claude/new":  {"error=offline"},
		"claude/work": {"session=20"},
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after recovery = %v; want %v", got, want)
	}
}

func TestQuotaRefreshWithoutReadersReturnsAtOnce(t *testing.T) {
	svc := quota.New(context.Background(), nil)
	svc.Refresh(context.Background())
	if view := svc.View(); len(view) != 0 {
		t.Fatalf("view = %+v", view)
	}
}

type subscriptionProbe struct {
	quotaFakeReader
	calls []string
	now   *int64
}

func (p *subscriptionProbe) ReadAccountPlanUsage(ctx context.Context, id string) (service.AccountPlanUsage, bool) {
	p.calls = append(p.calls, id)
	*p.now += 100
	n := float64(len(p.calls))
	return service.AccountPlanUsage{AccountID: id, Windows: []service.Quota{
		{Window: "session", UsedPercent: quotaPercent(n * 2), CreditBalance: quotaPercent(10 - n), MeasuredAt: *p.now, ResetsAt: 5000},
		{Window: "weekly", UsedPercent: quotaPercent(n), MeasuredAt: *p.now, ResetsAt: 9000},
	}}, true
}

func TestRunQuotaHistoryScopesFreshReadsAndSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	store := &quotaMemoryStore{}
	now := int64(10000)
	clock := func() time.Time { return time.UnixMilli(now) }
	probe := &subscriptionProbe{quotaFakeReader: quotaFakeReader{provider: "codex"}, now: &now}
	svc := quota.NewWithClock(ctx, store, clock, probe)
	stop := svc.Watch(ctx, "codex", "work", "id", true)
	now += 100
	stop()
	if !reflect.DeepEqual(probe.calls, []string{"work", "work"}) || probe.reads.Load() != 0 {
		t.Fatal(probe.calls)
	}
	if len(svc.View()[0].History) != 0 {
		t.Fatal("history attached to ordinary reads")
	}
	svc = quota.NewWithClock(ctx, store, clock)
	if len(svc.History("other")[0].History) != 0 || svc.History("")[0].History[0].RunID != "" {
		t.Fatal("unrelated run exposed")
	}
	h := svc.History("id")[0].History[0]
	if h.Concurrent || h.Session.EstimatedPercentPoints == nil || *h.Session.EstimatedPercentPoints != 2 ||
		h.Weekly.EstimatedPercentPoints == nil || *h.Weekly.EstimatedPercentPoints != 1 ||
		h.Session.EstimatedCredits == nil || *h.Session.EstimatedCredits != 1 {
		t.Fatalf("%+v", h)
	}
	h.AllocateWeeklyBudget(20)
	if h.EstimatedSubscriptionUSD == nil || *h.EstimatedSubscriptionUSD != .20 {
		t.Fatalf("weekly share: %+v", h)
	}
	*h.Session.After.CreditBalance = 1000
	if *svc.History("id")[0].History[0].Session.After.CreditBalance != 8 {
		t.Fatal("shared balance")
	}
}

func TestRunQuotaHistoryWithholdsAmbiguousDeltas(t *testing.T) {
	ctx := context.Background()
	now := int64(10000)
	svc := quota.NewWithClock(ctx, nil, func() time.Time { return time.UnixMilli(now) })
	record := func(reset int64) {
		svc.Record(ctx, "codex", "work", service.Quota{Window: "session", UsedPercent: quotaPercent(0), MeasuredAt: now, ResetsAt: reset})
	}
	record(5000)
	a := svc.Watch(ctx, "codex", "work", "a", false)
	b := svc.Watch(ctx, "codex", "work", "b", false)
	now += 100
	record(5000)
	a()
	b()
	c := svc.Watch(ctx, "codex", "work", "c", false)
	now += 100
	record(6000)
	c()
	d := svc.Watch(ctx, "codex", "work", "d", false)
	now += 100
	d()
	e := svc.Watch(ctx, "codex", "work", "e", false)
	now += 100
	record(6000)
	e()
	for id, reason := range map[string]string{"a": "concurrent", "b": "concurrent", "c": "reset_or_unknown", "d": "stale", "e": ""} {
		w := svc.History(id)[0].History[0].Session
		if w.Unavailable != reason || (w.EstimatedPercentPoints == nil) != (reason != "") {
			t.Fatalf("%s %+v", id, w)
		}
	}
}
