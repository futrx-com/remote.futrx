package tests

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
)

// usageProvider emits one turn's worth of events, ending in the completion
// event that carries the provider's usage payload.
type usageProvider struct {
	usage json.RawMessage
	fail  bool
}

func (*usageProvider) HistoryInput(history harness.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

func (p *usageProvider) ID() harnessservice.ProviderID                              { return harnessservice.ProviderClaude }
func (p *usageProvider) Parser(harnessservice.RunRequest) harnessservice.LineParser { return nil }

// Capabilities satisfies the interface qa added to harness.Provider. This double
// exists to record usage events, so it reports nothing rather than pretending
// to have a capability set.
func (p *usageProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{}, nil
}

func (p *usageProvider) Run(
	_ context.Context, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	now := time.Now().UnixMilli()
	emit(harnessservice.Event{T: now, Type: harnessservice.EventAssistantTextDelta, Text: "done"})
	if p.fail {
		emit(harnessservice.Event{
			T: now, Type: harnessservice.EventRunFailed, Provider: harnessservice.ProviderClaude,
			Message: "boom", Usage: p.usage,
		})
		return harnessservice.ErrRunFailed
	}
	emit(harnessservice.Event{
		T: now, Type: harnessservice.EventRunCompleted, Provider: harnessservice.ProviderClaude, Usage: p.usage,
	})
	return nil
}

type recordingLedger struct {
	events []usageservice.RunEvent
}

func (l *recordingLedger) RecordRun(_ context.Context, event usageservice.RunEvent) {
	l.events = append(l.events, event)
}

// stubApplicationTools satisfies the application-tool port so an application turn can
// reach the provider without a real capability registry.
type stubApplicationTools struct{}

func (stubApplicationTools) IssueApplicationTools(
	context.Context,
	service.ApplicationToolRequest,
) (service.ApplicationToolAccess, error) {
	return service.ApplicationToolAccess{Env: map[string]string{"REMOTE_APPLICATION_API": "http://127.0.0.1/agent-api", "REMOTE_APPLICATION_GRANT": "grant"}}, nil
}

func newUsagePromptService(
	t *testing.T,
	provider harnessservice.Provider,
	ledger service.UsageRecorder,
	options ...service.Option,
) (*service.Service, *memoryChats, chat.Meta) {
	t.Helper()
	store := newMemoryChats()
	meta, err := store.Create(context.Background(), chat.Meta{
		ID:        "abcdef123456",
		Title:     "existing",
		Provider:  provider.ID(),
		Model:     "claude-sonnet-4-5",
		ProjectID: "aaaa1111",
		Cwd:       t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(
		store, nil, service.NewHub(store), registry,
		append([]service.Option{service.WithUsageRecorder(ledger)}, options...)...,
	)
	return svc, store, meta
}

func TestStartRecordsOneLedgerEntryPerCompletedRun(t *testing.T) {
	ledger := &recordingLedger{}
	provider := &usageProvider{usage: json.RawMessage(
		`{"input_tokens":120,"output_tokens":30,"total_cost_usd":0.11,"model":"claude-opus-4-5"}`,
	)}
	svc, _, meta := newUsagePromptService(t, provider, ledger)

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

	if len(ledger.events) != 1 {
		t.Fatalf("ledger entries = %d, want 1: %+v", len(ledger.events), ledger.events)
	}
	event := ledger.events[0]
	if event.ChatID != string(meta.ID) || event.ProjectID != "aaaa1111" {
		t.Fatalf("unexpected identity: %+v", event)
	}
	if event.UserEmail != "member@example.com" || event.Provider != string(harnessservice.ProviderClaude) {
		t.Fatalf("unexpected attribution: %+v", event)
	}
	if event.Scheduled {
		t.Fatalf("interactive run marked scheduled: %+v", event)
	}
	if event.RunID == "" {
		t.Fatal("run id must identify the turn")
	}
	if event.At == 0 {
		t.Fatal("run must be timestamped")
	}
	if event.Status != "succeeded" {
		t.Fatalf("status = %q", event.Status)
	}
	usage, ok := harnessservice.ParseUsage(event.Usage)
	if !ok || usage.InputTokens != 120 || usage.CostUSD == nil || *usage.CostUSD != 0.11 {
		t.Fatalf("usage payload lost: %s", event.Usage)
	}
}

// A run that does not complete is recorded once, with its status and the last
// usage its provider reported. The chat keeps the same, so a rebuild can
// reproduce the entry.
func TestStartRecordsRunsThatDoNotComplete(t *testing.T) {
	const reported = `{"input_tokens":9,"output_tokens":4}`
	update := func(usage string) harnessservice.Event {
		return harnessservice.Event{Type: harnessservice.EventUsageUpdated, AccountID: "work", Usage: json.RawMessage(usage)}
	}
	for _, test := range []struct {
		name   string
		events []harnessservice.Event
		err    error
		cancel bool
		status string
		usage  string
	}{
		{"failure with usage", []harnessservice.Event{update(`{"input_tokens":5}`), {Type: harnessservice.EventRunFailed, Message: "boom", Usage: json.RawMessage(reported)}}, harnessservice.ErrRunFailed, false, "failed", reported},
		{"failure after repeated totals", []harnessservice.Event{update(`{"input_tokens":5}`), update(reported), update(reported), {Type: harnessservice.EventRunFailed, Message: "boom"}}, harnessservice.ErrRunFailed, false, "failed", reported},
		{"process that only exits", []harnessservice.Event{update(reported)}, errors.New("exit status 1"), false, "failed", reported},
		{"failure without usage", nil, errors.New("exit status 1"), false, "failed", ""},
		{"turn the agent interrupted", []harnessservice.Event{update(reported), {Type: harnessservice.EventRunInterrupted}}, nil, false, "interrupted", reported},
		{"run the user stopped", []harnessservice.Event{update(reported)}, nil, true, "interrupted", reported},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := &recordingLedger{}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			provider := &endingProvider{scriptedProvider: scriptedProvider{id: harnessservice.ProviderClaude, events: test.events, err: test.err}}
			if test.cancel {
				provider.end = cancel
			}
			svc, store, meta := newUsagePromptService(t, provider, ledger)
			handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "hello", Actor: service.Actor{Email: "member@example.com"}, ParentContext: ctx}, nil)
			if err != nil {
				t.Fatal(err)
			}
			<-handle.Done

			if len(ledger.events) != 1 {
				t.Fatalf("ledger entries = %+v, want 1", ledger.events)
			}
			entry := ledger.events[0]
			if entry.Status != test.status || string(entry.Usage) != test.usage || entry.RunID != handle.TurnID || entry.UserEmail != "member@example.com" {
				t.Fatalf("entry = %+v (usage %s)", entry, entry.Usage)
			}
			if len(test.events) > 0 && entry.AccountID != "work" {
				t.Fatalf("account = %q", entry.AccountID)
			}
			events, _ := store.ReadEvents(context.Background(), meta.ID)
			last := events[len(events)-1]
			if last.Type != "usage_update" || last.Status != test.status || string(last.Usage) != test.usage || last.T != entry.At ||
				last.TurnID != entry.RunID || last.UserEmail != entry.UserEmail || last.AccountID != entry.AccountID || last.Model != entry.Model {
				t.Fatalf("closing event = %+v; entry = %+v", last, entry)
			}
		})
	}
}

// endingProvider runs its script and then calls end, if set.
type endingProvider struct {
	scriptedProvider
	end func()
}

func (p *endingProvider) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	err := p.scriptedProvider.Run(ctx, req, emit)
	if p.end != nil {
		p.end()
	}
	return err
}

// Application turns are billed to their captured owner and retain their origin
// without interpreting the application's workflow as scheduling.
func TestStartRecordsApplicationOrigin(t *testing.T) {
	for _, applicationID := range []string{"build-monitor", "scheduled-tasks"} {
		t.Run(applicationID, func(t *testing.T) {
			ledger := &recordingLedger{}
			provider := &usageProvider{usage: json.RawMessage(`{"input_tokens":5,"output_tokens":1}`)}
			svc, _, meta := newUsagePromptService(
				t, provider, ledger, service.WithApplicationToolIssuer(stubApplicationTools{}),
			)

			handle, err := svc.Start(service.StartInput{
				ChatID:                meta.ID,
				Prompt:                "check the result",
				Actor:                 service.Actor{Email: "owner@example.com"},
				ApplicationInstanceID: "instance-1",
				ApplicationID:         applicationID,
				ApplicationRequestID:  "run-1",
				ParentContext:         context.Background(),
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			<-handle.Done

			if len(ledger.events) != 1 {
				t.Fatalf("ledger entries = %d, want 1: %+v", len(ledger.events), ledger.events)
			}
			entry := ledger.events[0]
			if entry.Scheduled || entry.UserEmail != "owner@example.com" || entry.ApplicationID != applicationID || entry.ApplicationRequestID != "run-1" || entry.RunID != handle.TurnID {
				t.Fatalf("unexpected application entry: %+v", entry)
			}
		})
	}
}

func TestStartWithoutLedgerStillRuns(t *testing.T) {
	provider := &usageProvider{usage: json.RawMessage(`{"input_tokens":1}`)}
	svc, store, meta := newUsagePromptService(t, provider, nil)

	handle, err := svc.Start(service.StartInput{
		ChatID:        meta.ID,
		Prompt:        "hello",
		ParentContext: context.Background(),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-handle.Done

	events, err := store.ReadEvents(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	var completed bool
	var turnID string
	for _, event := range events {
		if event.TurnID == "" {
			t.Fatalf("persisted event has no turn id: %#v", event)
		}
		if turnID == "" {
			turnID = event.TurnID
		} else if event.TurnID != turnID {
			t.Fatalf("one prompt produced multiple turn ids: %#v", events)
		}
		if event.Type == "complete" {
			completed = true
		}
	}
	if !completed {
		t.Fatalf("expected the turn to complete without a ledger: %+v", events)
	}
}
