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

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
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
