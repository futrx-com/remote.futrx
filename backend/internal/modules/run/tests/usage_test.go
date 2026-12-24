package tests

import (
	"context"
	"encoding/json"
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
	usage, ok := harnessservice.ParseUsage(event.Usage)
	if !ok || usage.InputTokens != 120 || usage.CostUSD == nil || *usage.CostUSD != 0.11 {
		t.Fatalf("usage payload lost: %s", event.Usage)
	}
}

func TestStartRecordsFailedSpendOnce(t *testing.T) {
	ledger := &recordingLedger{}
	provider := &usageProvider{fail: true, usage: json.RawMessage(`{"input_tokens":9}`)}
	svc, store, meta := newUsagePromptService(t, provider, ledger)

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

	events, err := store.ReadEvents(context.Background(), meta.ID)
	if err != nil || len(events) == 0 {
		t.Fatalf("events %v: %v", events, err)
	}
	failure := events[len(events)-1]
	if failure.Type != "error" || string(failure.Usage) != string(provider.usage) {
		t.Fatalf("partial usage lost: %v", failure)
	}
	if len(ledger.events) != 1 || ledger.events[0].Status != "failed" || string(ledger.events[0].Usage) != string(provider.usage) {
		t.Fatalf("failed spend missing: %+v", ledger.events)
	}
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
