package audit

import (
	"context"
	"testing"
	"time"
)

// prunedCalls returns the cutoffs the store was asked to prune at.
func (s *fakeStore) prunedCalls() []time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Time(nil), s.pruned...)
}

// waitForPrunes waits until the store has been pruned at least n times.
func waitForPrunes(t *testing.T, store *fakeStore, n int) []time.Time {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if calls := store.prunedCalls(); len(calls) >= n {
			return calls
		}
		if time.Now().After(deadline) {
			t.Fatalf("store pruned %d times, want at least %d", len(store.prunedCalls()), n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestJanitorPrunesAtStartAndOnEveryTickUntilCanceled(t *testing.T) {
	store := &fakeStore{pruneN: 1}
	now := time.Date(2026, time.August, 15, 12, 0, 0, 0, time.UTC)
	service := New(store, WithRetentionMonths(3), fixedClock(now))
	ctx, cancel := context.WithCancel(context.Background())

	service.StartJanitor(ctx, 5*time.Millisecond)
	calls := waitForPrunes(t, store, 3)
	// Three months of retention keep this month and the two before it.
	want := time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)
	for _, oldest := range calls {
		if !oldest.Equal(want) {
			t.Fatalf("pruned at %v, want %v", oldest, want)
		}
	}

	cancel()
	time.Sleep(20 * time.Millisecond) // let a tick already in flight finish
	stopped := len(store.prunedCalls())
	time.Sleep(30 * time.Millisecond)
	if got := len(store.prunedCalls()); got != stopped {
		t.Fatalf("janitor pruned %d more times after its context was canceled", got-stopped)
	}
}

func TestJanitorUsesADailyIntervalByDefault(t *testing.T) {
	store := &fakeStore{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	New(store, WithRetentionMonths(1)).StartJanitor(ctx, 0)
	waitForPrunes(t, store, 1) // the first prune runs at once
	time.Sleep(30 * time.Millisecond)
	if got := len(store.prunedCalls()); got != 1 {
		t.Fatalf("pruned %d times within 30ms, want only the first (the next is a day away)", got)
	}
}

func TestJanitorDoesNothingWithoutRetentionOrStore(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	disabled := &fakeStore{}
	New(disabled, WithRetentionMonths(0)).StartJanitor(ctx, time.Millisecond)
	New(nil).StartJanitor(ctx, time.Millisecond)
	var missing *Service
	missing.StartJanitor(ctx, time.Millisecond)

	time.Sleep(20 * time.Millisecond)
	if got := len(disabled.prunedCalls()); got != 0 {
		t.Fatalf("janitor with retention disabled pruned %d times", got)
	}
}

func TestRetentionMonthsReportsTheConfiguredWindow(t *testing.T) {
	if got := New(&fakeStore{}).RetentionMonths(); got != DefaultRetentionMonths {
		t.Errorf("default = %d, want %d", got, DefaultRetentionMonths)
	}
	if got := New(&fakeStore{}, WithRetentionMonths(6)).RetentionMonths(); got != 6 {
		t.Errorf("configured = %d, want 6", got)
	}
	var missing *Service
	if got := missing.RetentionMonths(); got != 0 {
		t.Errorf("nil service = %d, want 0", got)
	}
}

func TestNopRecorderAcceptsEntries(t *testing.T) {
	// A recorder that drops everything is what services get when auditing
	// is not wired; recording through it must simply do nothing.
	Nop{}.Record(context.Background(), Entry{Action: "test.action"})
	RecorderOrNop(nil).Record(context.Background(), Entry{Action: "test.action"})
}
