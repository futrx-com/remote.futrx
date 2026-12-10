package prompt

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	serviceusage "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/runhub"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

// usageProvider emits one turn's worth of events, ending in the completion
// event that carries the provider's usage payload.
type usageProvider struct {
	usage json.RawMessage
	fail  bool
}

func (*usageProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harness.PromptWithHistory(history, prompt)
}

func (p *usageProvider) ID() harness.ProviderID                       { return harness.ProviderClaude }
func (p *usageProvider) Parser(harness.RunRequest) harness.LineParser { return nil }

// Capabilities satisfies the interface qa added to harness.Provider. This double
// exists to record usage events, so it reports nothing rather than pretending
// to have a capability set.
func (p *usageProvider) Capabilities(context.Context, harness.CapabilityRequest) (harness.Capabilities, error) {
	return harness.Capabilities{}, nil
}

func (p *usageProvider) Run(
	_ context.Context, _ harness.RunRequest, emit func(harness.Event)) error {
	now := time.Now().UnixMilli()
	emit(harness.Event{T: now, Type: harness.EventAssistantTextDelta, Text: "done"})
	if p.fail {
		emit(harness.Event{
			T: now, Type: harness.EventRunFailed, Provider: harness.ProviderClaude,
			Message: "boom", Usage: p.usage,
		})
		return harness.ErrRunFailed
	}
	emit(harness.Event{
		T: now, Type: harness.EventRunCompleted, Provider: harness.ProviderClaude, Usage: p.usage,
	})
	return nil
}

type recordingLedger struct {
	events []serviceusage.RunEvent
}

func (l *recordingLedger) RecordRun(_ context.Context, event serviceusage.RunEvent) {
	l.events = append(l.events, event)
}

// stubApplicationTools satisfies the application-tool port so an application turn can
// reach the provider without a real capability registry.
type stubApplicationTools struct{}

func (stubApplicationTools) IssueApplicationTools(
	context.Context,
	ApplicationToolRequest,
) (ApplicationToolAccess, error) {
	return ApplicationToolAccess{Env: map[string]string{"REMOTE_APPLICATION_API": "http://127.0.0.1/agent-api", "REMOTE_APPLICATION_GRANT": "grant"}}, nil
}

func newUsagePromptService(
	t *testing.T,
	provider harness.Provider,
	ledger UsageRecorder,
	options ...Option,
) (*Service, servicechat.Repository, servicechat.Meta) {
	t.Helper()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	meta, err := store.Create(context.Background(), servicechat.Meta{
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
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	service := New(
		store, nil, nil, runhub.New(store), registry,
		append([]Option{WithUsageRecorder(ledger)}, options...)...,
	)
	return service, store, meta
}

func TestStartRecordsOneLedgerEntryPerCompletedRun(t *testing.T) {
	ledger := &recordingLedger{}
	provider := &usageProvider{usage: json.RawMessage(
		`{"input_tokens":120,"output_tokens":30,"total_cost_usd":0.11,"model":"claude-opus-4-5"}`,
	)}
	service, _, meta := newUsagePromptService(t, provider, ledger)

	handle, err := service.Start(StartInput{
		ChatID:        meta.ID,
		Prompt:        "hello",
		Actor:         Actor{Email: "member@example.com"},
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
	if event.UserEmail != "member@example.com" || event.Provider != string(harness.ProviderClaude) {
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
	usage, ok := harness.ParseUsage(event.Usage)
	if !ok || usage.InputTokens != 120 || usage.CostUSD == nil || *usage.CostUSD != 0.11 {
		t.Fatalf("usage payload lost: %s", event.Usage)
	}
}

// A failed run's token counts are not persisted in the chat event log, so the
// ledger skips them; otherwise a rebuild could never reproduce the file.
func TestStartDoesNotRecordFailedRuns(t *testing.T) {
	ledger := &recordingLedger{}
	provider := &usageProvider{fail: true, usage: json.RawMessage(`{"input_tokens":9}`)}
	service, _, meta := newUsagePromptService(t, provider, ledger)

	handle, err := service.Start(StartInput{
		ChatID:        meta.ID,
		Prompt:        "hello",
		Actor:         Actor{Email: "member@example.com"},
		ParentContext: context.Background(),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-handle.Done

	if len(ledger.events) != 0 {
		t.Fatalf("failed run was billed: %+v", ledger.events)
	}
}

// Application turns are billed to their captured owner and retain their origin
// without interpreting the application's workflow as scheduling.
func TestStartRecordsApplicationOrigin(t *testing.T) {
	for _, applicationID := range []string{"build-monitor", "scheduled-tasks"} {
		t.Run(applicationID, func(t *testing.T) {
			ledger := &recordingLedger{}
			provider := &usageProvider{usage: json.RawMessage(`{"input_tokens":5,"output_tokens":1}`)}
			service, _, meta := newUsagePromptService(
				t, provider, ledger, WithApplicationToolIssuer(stubApplicationTools{}),
			)

			handle, err := service.Start(StartInput{
				ChatID:                meta.ID,
				Prompt:                "check the result",
				Actor:                 Actor{Email: "owner@example.com"},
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
	service, store, meta := newUsagePromptService(t, provider, nil)

	handle, err := service.Start(StartInput{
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
