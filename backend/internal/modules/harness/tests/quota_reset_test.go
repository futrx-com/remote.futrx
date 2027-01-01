package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
)

// quotaFakeResetter is a quotaFakeReader that also uses resets, answering
// with the result and error the test set.
type quotaFakeResetter struct {
	quotaFakeReader
	result   service.LimitResetResult
	err      error
	requests []service.LimitResetRequest
	ctxErr   error
}

func (r *quotaFakeResetter) UseLimitReset(ctx context.Context, _ string, request service.LimitResetRequest) (service.LimitResetResult, error) {
	r.requests = append(r.requests, request)
	r.ctxErr = ctx.Err()
	return r.result, r.err
}

// quotaAuditLog keeps the entries recorded.
type quotaAuditLog struct{ entries []coreaudit.Entry }

func (l *quotaAuditLog) Record(_ context.Context, entry coreaudit.Entry) {
	l.entries = append(l.entries, entry)
}

func TestQuotaResetsAreKeptAndDropOnceExpired(t *testing.T) {
	store := &quotaMemoryStore{}
	now := time.Unix(1_000, 0)
	clock := func() time.Time { return now }
	codex := &quotaFakeReader{provider: service.ProviderCodex}
	codex.set(
		service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 90)},
			Resets: &service.LimitResets{Available: 2, Items: []service.LimitReset{{ID: "soon", ExpiresAt: 2_000}, {ID: "later", ExpiresAt: 9_000}}}},
		service.AccountPlanUsage{AccountID: "silent", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 1)}},
	)
	svc := quota.NewWithClock(context.Background(), store, clock, codex)
	svc.RefreshResets(context.Background())

	// A run's window keeps the resets, and the plan-limits view hides them.
	svc.Record(context.Background(), service.ProviderCodex, "work", quotaUsedWindow(service.QuotaWindowWeekly, 95))
	for _, view := range svc.View() {
		if view.Resets != nil {
			t.Fatalf("the plan-limits view shows resets: %+v", view)
		}
	}

	now = time.Unix(2_000, 0)
	want := []quota.AccountResets{{Provider: "codex", AccountID: "work",
		LimitResets: service.LimitResets{Available: 1, Items: []service.LimitReset{{ID: "later", ExpiresAt: 9_000}}}}}
	if got := svc.Resets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("resets = %+v; want %+v", got, want)
	}
	// They survive a restart.
	if got := quota.NewWithClock(context.Background(), store, clock).Resets(); !reflect.DeepEqual(got, want) {
		t.Fatalf("resets after a restart = %+v; want %+v", got, want)
	}
}

func TestQuotaRefreshResetsAcceptsAnOlderAnswer(t *testing.T) {
	now := time.Unix(1_000, 0)
	codex := &quotaFakeReader{provider: service.ProviderCodex}
	svc := quota.NewWithClock(context.Background(), nil, func() time.Time { return now }, codex)
	for _, step := range []struct {
		wait    time.Duration
		refresh func(context.Context)
		reads   int32
	}{
		{0, svc.RefreshResets, 1},
		{quota.ResetCheckInterval - time.Second, svc.RefreshResets, 1},
		{0, svc.Refresh, 2},
		{quota.ResetCheckInterval, svc.RefreshResets, 3},
	} {
		now = now.Add(step.wait)
		step.refresh(context.Background())
		if got := codex.reads.Load(); got != step.reads {
			t.Fatalf("reads = %d; want %d", got, step.reads)
		}
	}
}

func TestQuotaUseResetFilesTheNewPlanAndAuditsTheAttempt(t *testing.T) {
	codex := &quotaFakeResetter{quotaFakeReader: quotaFakeReader{provider: service.ProviderCodex}}
	codex.result = service.LimitResetResult{Outcome: service.LimitResetUsed, Usage: &service.AccountPlanUsage{
		AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 0)}, Resets: &service.LimitResets{Available: 1},
	}}
	claude := &quotaFakeReader{provider: service.ProviderClaude}
	log := &quotaAuditLog{}
	svc := quota.New(context.Background(), nil, claude, codex).WithAudit(log)
	request := service.LimitResetRequest{ResetID: "credit-1", AttemptID: "attempt-1"}

	outcome, err := svc.UseReset(context.Background(), service.ProviderCodex, "work", request)
	if err != nil || outcome != service.LimitResetUsed || !reflect.DeepEqual(codex.requests, []service.LimitResetRequest{request}) {
		t.Fatalf("UseReset() = %q, %v with %+v", outcome, err, codex.requests)
	}
	if got := quotaWindowsOf(svc.View()); !reflect.DeepEqual(got, map[string][]string{"codex/work": {"weekly=0"}}) {
		t.Fatalf("view after the reset = %v", got)
	}
	if got := svc.Resets(); len(got) != 1 || got[0].Available != 1 {
		t.Fatalf("resets after the reset = %+v", got)
	}

	codex.err = errors.New("not confirmed")
	if _, err := svc.UseReset(context.Background(), service.ProviderCodex, "work", request); !errors.Is(err, codex.err) {
		t.Fatalf("failed UseReset() = %v", err)
	}
	if len(log.entries) != 2 || log.entries[0].Action != coreaudit.ActionSettingsAgentLimitReset || !log.entries[0].OK ||
		log.entries[0].Meta["accountId"] != "work" || log.entries[1].OK {
		t.Fatalf("audit = %+v", log.entries)
	}
	if _, err := svc.UseReset(context.Background(), service.ProviderClaude, "", request); !errors.Is(err, service.ErrLimitResetsUnsupported) {
		t.Fatalf("UseReset() of a harness without resets = %v", err)
	}
}

func TestQuotaUseResetWaitsForARunningRead(t *testing.T) {
	codex := &quotaFakeResetter{quotaFakeReader: quotaFakeReader{
		provider: service.ProviderCodex, started: make(chan struct{}), release: make(chan struct{}),
	}}
	codex.set(service.AccountPlanUsage{AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 100)}})
	codex.result = service.LimitResetResult{Outcome: service.LimitResetUsed, Usage: &service.AccountPlanUsage{
		AccountID: "work", Windows: []service.Quota{quotaUsedWindow(service.QuotaWindowWeekly, 0)},
	}}
	svc := quota.New(context.Background(), nil, codex)
	go svc.Refresh(context.Background())
	<-codex.started

	// A caller who leaves before the provider is asked uses nothing.
	gone, leave := context.WithCancel(context.Background())
	leave()
	if _, err := svc.UseReset(gone, service.ProviderCodex, "work", service.LimitResetRequest{}); !errors.Is(err, context.Canceled) || len(codex.requests) != 0 {
		t.Fatalf("UseReset() after leaving = %v with %d requests", err, len(codex.requests))
	}

	done := make(chan error)
	go func() {
		_, err := svc.UseReset(context.Background(), service.ProviderCodex, "work", service.LimitResetRequest{})
		done <- err
	}()
	close(codex.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// The read that began before the reset must not overwrite what followed.
	if got := quotaWindowsOf(svc.View()); !reflect.DeepEqual(got, map[string][]string{"codex/work": {"weekly=0"}}) {
		t.Fatalf("view = %v", got)
	}
}
