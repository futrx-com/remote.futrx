package tests

import (
	"context"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
)

// quotaOwnedReading returns a fresh codex/work reading with both windows set.
func quotaOwnedReading() quota.AccountQuota {
	return quota.AccountQuota{
		Provider:  "codex",
		AccountID: "work",
		Session:   &service.Quota{Window: service.QuotaWindowSession, UsedPercent: quotaPercent(20), Status: "allowed"},
		Weekly:    &service.Quota{Window: service.QuotaWindowWeekly, UsedPercent: quotaPercent(60), Status: "allowed_warning"},
	}
}

// quotaCorruptReading changes both of reading's windows in place.
func quotaCorruptReading(reading quota.AccountQuota) {
	for _, window := range []*service.Quota{reading.Session, reading.Weekly} {
		*window.UsedPercent = 99
		window.Status = "changed"
	}
}

// quotaAssertOwnedReading fails unless svc still shows exactly
// quotaOwnedReading.
func quotaAssertOwnedReading(t *testing.T, svc *quota.Service) {
	t.Helper()
	want := []quota.AccountView{{AccountQuota: quotaOwnedReading()}}
	if got := svc.View(); !reflect.DeepEqual(got, want) {
		t.Fatalf("service state changed through an external reference: got %+v, want %+v", got, want)
	}
}

func TestQuotaRecordOwnsInputAndRepositorySnapshots(t *testing.T) {
	store := &quotaMemoryStore{}
	svc := quota.New(context.Background(), store)
	input := quotaOwnedReading()
	svc.Record(context.Background(), " codex ", " work ", *input.Session)
	svc.Record(context.Background(), " codex ", " work ", *input.Weekly)
	quotaCorruptReading(input)
	quotaAssertOwnedReading(t, svc)

	quotaCorruptReading(store.readings[0])
	store.readings = nil
	quotaAssertOwnedReading(t, svc)
}

func TestQuotaServiceOwnsLoadedReadings(t *testing.T) {
	store := &quotaMemoryStore{readings: []quota.AccountQuota{quotaOwnedReading()}}
	svc := quota.New(context.Background(), store)
	quotaCorruptReading(store.readings[0])
	store.readings = nil
	quotaAssertOwnedReading(t, svc)
}

func TestQuotaViewReturnsIndependentWindows(t *testing.T) {
	store := &quotaMemoryStore{readings: []quota.AccountQuota{quotaOwnedReading()}}
	svc := quota.New(context.Background(), store)
	view := svc.View()
	quotaCorruptReading(view[0].AccountQuota)
	view[0].Provider = "changed"
	view[0].AccountID = "changed"
	view[0].Session = nil
	view[0].Weekly = nil
	quotaAssertOwnedReading(t, svc)
}

// quotaBlockedStore holds the first Save until releaseFirst is closed and
// signals when the first and second saves begin.
type quotaBlockedStore struct {
	enteredFirst  chan struct{}
	enteredSecond chan struct{}
	releaseFirst  chan struct{}
	calls         atomic.Int32
	mu            sync.Mutex
	readings      []quota.AccountQuota
}

func (s *quotaBlockedStore) Load(context.Context) ([]quota.AccountQuota, error) {
	return nil, nil
}

func (s *quotaBlockedStore) Save(_ context.Context, readings []quota.AccountQuota) error {
	switch s.calls.Add(1) {
	case 1:
		close(s.enteredFirst)
		<-s.releaseFirst
	case 2:
		close(s.enteredSecond)
	}
	s.mu.Lock()
	s.readings = readings
	s.mu.Unlock()
	return nil
}

func TestQuotaRecordSerializesPersistenceWithoutBlockingView(t *testing.T) {
	store := &quotaBlockedStore{
		enteredFirst: make(chan struct{}), enteredSecond: make(chan struct{}), releaseFirst: make(chan struct{}),
	}
	svc := quota.New(context.Background(), store)
	firstDone := make(chan struct{})
	go func() {
		svc.Record(context.Background(), service.ProviderCodex, "work", service.Quota{
			Window: service.QuotaWindowSession, UsedPercent: quotaPercent(20),
		})
		close(firstDone)
	}()
	<-store.enteredFirst
	var release sync.Once
	defer release.Do(func() { close(store.releaseFirst) })

	viewReady := make(chan []quota.AccountView, 1)
	go func() { viewReady <- svc.View() }()
	select {
	case view := <-viewReady:
		if len(view) != 1 || view[0].Session == nil || *view[0].Session.UsedPercent != 20 {
			t.Fatalf("View while saving = %+v", view)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("View blocked on persistence")
	}

	secondDone := make(chan struct{})
	go func() {
		svc.Record(context.Background(), service.ProviderCodex, "work", service.Quota{
			Window: service.QuotaWindowWeekly, UsedPercent: quotaPercent(60),
		})
		close(secondDone)
	}()
	select {
	case <-store.enteredSecond:
		t.Fatal("second snapshot reached persistence while the first save was unfinished")
	case <-time.After(100 * time.Millisecond):
	}
	select {
	case <-firstDone:
		t.Fatal("Record returned before its save finished")
	default:
	}
	release.Do(func() { close(store.releaseFirst) })
	for _, done := range []chan struct{}{firstDone, secondDone} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Record did not finish after persistence resumed")
		}
	}
	store.mu.Lock()
	saved := store.readings
	store.mu.Unlock()
	if len(saved) != 1 || saved[0].Session == nil || saved[0].Weekly == nil ||
		*saved[0].Session.UsedPercent != 20 || *saved[0].Weekly.UsedPercent != 60 {
		t.Fatalf("last persisted snapshot lost an observation: %+v", saved)
	}
	if store.calls.Load() != 2 {
		t.Fatalf("save calls = %d; want 2", store.calls.Load())
	}
}
