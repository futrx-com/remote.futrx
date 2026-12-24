package tests

import (
	"context"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

type recordedQuota struct {
	ctx       context.Context
	provider  harnessservice.ProviderID
	accountID string
	quota     harnessservice.Quota
}

type recordingQuota struct {
	readings []recordedQuota
	watched  []string
}

// WatchRun notes the run's start, and its end with the account it used.
func (r *recordingQuota) WatchRun(provider harnessservice.ProviderID, runID string) func(context.Context, string) {
	r.watched = append(r.watched, "start "+string(provider)+" "+runID)
	return func(_ context.Context, accountID string) {
		r.watched = append(r.watched, "end "+accountID+" "+runID)
	}
}

func (r *recordingQuota) Record(ctx context.Context, provider harnessservice.ProviderID, accountID string, quota harnessservice.Quota) {
	r.readings = append(r.readings, recordedQuota{ctx: ctx, provider: provider, accountID: accountID, quota: quota})
}

// quotaProvider reports one plan window the way a saved-account run does: the
// adapter stamps the account and leaves the provider for the relay to fill in.
type quotaProvider struct {
	usageProvider
	accountID string
	reading   harnessservice.Quota
}

func (p *quotaProvider) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	reading := p.reading
	emit(harnessservice.Event{T: time.Now().UnixMilli(), Type: harnessservice.EventQuotaUpdated, AccountID: p.accountID, Quota: &reading})
	return p.usageProvider.Run(ctx, req, emit)
}

func TestStartFilesPlanLimitsUnderTheAccountThatRan(t *testing.T) {
	recorder := &recordingQuota{}
	reading := harnessservice.Quota{Window: harnessservice.QuotaWindowSession, Status: "allowed", MeasuredAt: 123}
	provider := &quotaProvider{accountID: "work", reading: reading}
	svc, _, meta := newUsagePromptService(t, provider, &recordingLedger{}, service.WithQuotaRecorder(recorder))

	handle, err := svc.Start(service.StartInput{
		ChatID:        meta.ID,
		Prompt:        "hello",
		Actor:         service.Actor{Email: "member@example.com"},
		ParentContext: context.Background(),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-handle.Done

	if len(recorder.readings) != 1 {
		t.Fatalf("recorded = %+v", recorder.readings)
	}
	if len(recorder.watched) != 2 || recorder.watched[0] != "start claude "+handle.TurnID || recorder.watched[1] != "end work "+handle.TurnID {
		t.Fatalf("watched = %q", recorder.watched)
	}
	got := recorder.readings[0]
	if got.provider != harnessservice.ProviderClaude || got.accountID != "work" || got.quota != reading {
		t.Fatalf("recorded = %+v; want claude/work %+v", got, reading)
	}
}

// waitingQuotaProvider reports a plan window only after its run is
// cancelled, unless live is set.
type waitingQuotaProvider struct {
	scriptedProvider
	live    bool
	started chan struct{}
	reading harnessservice.Quota
}

func (p *waitingQuotaProvider) Run(ctx context.Context, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	close(p.started)
	if !p.live {
		<-ctx.Done()
	}
	reading := p.reading
	emit(harnessservice.Event{Type: harnessservice.EventQuotaUpdated, Provider: harnessservice.ProviderCodex, AccountID: "work", Quota: &reading})
	return ctx.Err()
}

func TestRecordQuotaPreservesValuesWithoutCancellation(t *testing.T) {
	type contextKey struct{}
	for _, live := range []bool{true, false} {
		parent, cancel := context.WithCancel(context.WithValue(context.Background(), contextKey{}, "run"))
		recorder := &recordingQuota{}
		reading := harnessservice.Quota{Window: harnessservice.QuotaWindowSession, MeasuredAt: 123}
		provider := &waitingQuotaProvider{scriptedProvider: scriptedProvider{id: harnessservice.ProviderCodex}, live: live, started: make(chan struct{}), reading: reading}
		store := newMemoryChats()
		meta, err := store.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex})
		if err != nil {
			t.Fatal(err)
		}
		registry := harnessservice.NewRegistry()
		if err := registry.Register(provider); err != nil {
			t.Fatal(err)
		}
		handle, err := service.New(store, nil, nil, registry, service.WithQuotaRecorder(recorder)).Start(service.StartInput{ChatID: meta.ID, Prompt: "hi", ParentContext: parent}, nil)
		if err != nil {
			t.Fatal(err)
		}
		<-provider.started
		if !live {
			cancel()
		}
		awaitIdle(t, handle)
		cancel()
		if len(recorder.readings) != 1 {
			t.Fatalf("recorded = %+v", recorder.readings)
		}
		got := recorder.readings[0]
		if got.quota != reading || got.provider != harnessservice.ProviderCodex || got.accountID != "work" {
			t.Fatalf("recorded = %+v", got)
		}
		if got.ctx.Err() != nil {
			t.Fatalf("recording context is cancelled: %v", got.ctx.Err())
		}
		if got.ctx.Value(contextKey{}) != "run" {
			t.Fatal("recording context lost request values")
		}
		if got.ctx.Done() != nil {
			t.Fatal("a later prompt cancellation can still cancel quota persistence")
		}
	}
}

func TestRecordQuotaDropsOtherEventsAndMissingReadings(t *testing.T) {
	reading := &harnessservice.Quota{Window: harnessservice.QuotaWindowWeekly}
	for _, withRecorder := range []bool{true, false} {
		recorder := &recordingQuota{}
		// A recorder ignores a window on another event and an empty reading;
		// without a recorder, a reading is dropped.
		provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
			{Type: harnessservice.EventQuotaUpdated},
			{Type: harnessservice.EventRunCompleted, Quota: reading},
		}}
		if !withRecorder {
			provider.events = append(provider.events, harnessservice.Event{Type: harnessservice.EventQuotaUpdated, Quota: reading})
		}
		store := newMemoryChats()
		meta, err := store.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex})
		if err != nil {
			t.Fatal(err)
		}
		registry := harnessservice.NewRegistry()
		if err := registry.Register(provider); err != nil {
			t.Fatal(err)
		}
		var options []service.Option
		if withRecorder {
			options = append(options, service.WithQuotaRecorder(recorder))
		}
		handle, err := service.New(store, nil, nil, registry, options...).Start(service.StartInput{ChatID: meta.ID, Prompt: "hi"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitIdle(t, handle)
		if len(recorder.readings) != 0 {
			t.Fatalf("unexpected readings: %+v", recorder.readings)
		}
		events, _ := store.ReadEvents(context.Background(), meta.ID)
		for _, ev := range events {
			if ev.Type != "user" && ev.Type != "complete" {
				t.Fatalf("quota observation became a persisted chat event: %+v", ev)
			}
		}
	}
}
