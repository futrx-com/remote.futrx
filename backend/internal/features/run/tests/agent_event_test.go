package tests

import (
	"context"
	"encoding/json"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// scriptedProvider emits a fixed list of events for every run.
type scriptedProvider struct {
	id       harnessservice.ProviderID
	events   []harnessservice.Event
	err      error
	requests []harnessservice.RunRequest
}

func (p *scriptedProvider) ID() harnessservice.ProviderID { return p.id }
func (p *scriptedProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: p.id}, nil
}
func (p *scriptedProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}
func (p *scriptedProvider) Run(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.requests = append(p.requests, req)
	for _, ev := range p.events {
		emit(ev)
	}
	return p.err
}

// runScripted runs one prompt on a chat of provider and returns the events
// the chat stored, without the user message.
func runScripted(t *testing.T, provider *scriptedProvider) ([]servicechat.Event, *memoryChats, servicechat.Meta) {
	t.Helper()
	store := newMemoryChats()
	meta, err := store.Create(context.Background(), servicechat.Meta{ID: "abcdef123456", Provider: provider.id})
	if err != nil {
		t.Fatal(err)
	}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, service.NewHub(store), registry)
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)
	events, err := store.ReadEvents(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || events[0].Type != "user" {
		t.Fatalf("missing user message: %+v", events)
	}
	return events[1:], store, meta
}

func TestChatEventFromAgentEventKeepsProviderlessSessionGeneric(t *testing.T) {
	// The relay attributes a session to the selected provider; a provider
	// without legacy session fields keeps the session generic.
	provider := &scriptedProvider{id: "future-agent", events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventSessionUpdated, SessionID: "claude-session"},
	}}
	events, _, _ := runScripted(t, provider)
	if ev := events[0]; ev.Type != "session" || ev.SessionID != "claude-session" || ev.ClaudeSessionID != "" || ev.CodexSessionID != "" || ev.T != 123 {
		t.Fatalf("unexpected chat event: %#v", ev)
	}
}

func TestEmitAgentEventUsesSelectedProviderWhenAdapterOmitsIt(t *testing.T) {
	provider := &scriptedProvider{id: "future-agent", events: []harnessservice.Event{
		{Type: harnessservice.EventSessionUpdated, SessionID: "future-session"},
	}}
	events, store, meta := runScripted(t, provider)
	stored, err := store.Get(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SessionID("future-agent") != "future-session" || stored.ClaudeSessionID != "" {
		t.Fatalf("stored sessions = %#v, claude = %q", stored.Sessions, stored.ClaudeSessionID)
	}
	if emitted := events[0]; emitted.Provider != "future-agent" || emitted.SessionID != "future-session" || emitted.ClaudeSessionID != "" {
		t.Fatalf("emitted session = %#v", emitted)
	}
}

func TestChatEventFromAgentEventMapsCodexSession(t *testing.T) {
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventSessionUpdated, Provider: harnessservice.ProviderCodex, SessionID: "codex-thread", Model: "gpt-5"},
	}}
	events, store, meta := runScripted(t, provider)
	if ev := events[0]; ev.Type != "session" || ev.SessionID != "codex-thread" || ev.CodexSessionID != "codex-thread" || ev.Provider != servicechat.ProviderCodex {
		t.Fatalf("unexpected chat event: %#v", ev)
	}
	stored, err := store.Get(context.Background(), meta.ID)
	if err != nil || stored.CodexSessionID != "codex-thread" || stored.Model != "gpt-5" || stored.ForkPending {
		t.Fatalf("stored chat = %+v, %v", stored, err)
	}
}

func TestChatEventFromAgentEventPersistsCompletionProvider(t *testing.T) {
	provider := &scriptedProvider{id: "future-agent", events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventRunCompleted, Usage: json.RawMessage(`{"schema_version":1,"input_tokens":7}`)},
	}}
	events, _, _ := runScripted(t, provider)
	if ev := events[0]; ev.Type != "complete" || ev.Provider != "future-agent" || string(ev.Usage) != `{"schema_version":1,"input_tokens":7}` {
		t.Fatalf("unexpected completion event: %#v", ev)
	}
}

// A provider that already reported its final error ends the turn with a
// failure without a message, which adds no second error to the chat.
func TestChatEventFromAgentEventSkipsAFailureWithoutMessage(t *testing.T) {
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventError, Message: "usage limit", IsError: true},
		{T: 124, Type: harnessservice.EventRunFailed, IsError: true},
	}}
	events, _, _ := runScripted(t, provider)
	var errorsSeen []string
	for _, ev := range events {
		if ev.Type == "error" {
			errorsSeen = append(errorsSeen, ev.Message)
		}
	}
	if len(errorsSeen) != 1 || errorsSeen[0] != "usage limit" {
		t.Fatalf("stored errors = %q, want only the reported one", errorsSeen)
	}
}

func TestChatEventFromAgentEventPersistsTurnStatusProvider(t *testing.T) {
	provider := &scriptedProvider{id: harnessservice.ProviderMiniMax, events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventTurnStatus, Status: "inProgress"},
	}}
	events, _, _ := runScripted(t, provider)
	if ev := events[0]; ev.Type != "turn_status" || ev.Provider != servicechat.Provider(harnessservice.ProviderMiniMax) || ev.Status != "inProgress" {
		t.Fatalf("unexpected turn status event: %#v", ev)
	}
}

func TestChatEventFromAgentEventPreservesMessageIdentity(t *testing.T) {
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
		{T: 123, Type: harnessservice.EventAssistantTextDelta, ItemID: "message-1", Text: "hello"},
		{T: 124, Type: harnessservice.EventReasoningDelta, ItemID: "item", MessageID: "reasoning-1", Text: "thinking"},
	}}
	events, _, _ := runScripted(t, provider)
	if ev := events[0]; ev.Type != "assistant_text" || ev.MessageID != "message-1" || ev.Text != "hello" {
		t.Fatalf("assistant identity was lost: %#v", ev)
	}
	if ev := events[1]; ev.Type != "thinking" || ev.MessageID != "reasoning-1" || ev.Text != "thinking" {
		t.Fatalf("reasoning identity was lost: %#v", ev)
	}
}

func TestChatEventFromAgentEventMapsToolLifecycle(t *testing.T) {
	input := json.RawMessage(`{"cmd":"go test ./..."}`)
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
		{T: 456, Type: harnessservice.EventToolStarted, ItemID: "tool-1", ToolName: "Bash", Input: input},
		{T: 789, Type: harnessservice.EventToolCompleted, ItemID: "tool-1", Output: "ok"},
	}}
	events, _, _ := runScripted(t, provider)
	if start := events[0]; start.Type != "tool_use_start" || start.ID != "tool-1" || start.Name != "Bash" || string(start.Input) != string(input) {
		t.Fatalf("unexpected start event: %#v", start)
	}
	if end := events[1]; end.Type != "tool_use_end" || end.ID != "tool-1" || end.Output != "ok" || end.IsError {
		t.Fatalf("unexpected end event: %#v", end)
	}
}

func TestChatEventFromAgentEventKeepsRecordedInteractionAnswers(t *testing.T) {
	data := json.RawMessage(`{"answers":{"env":["staging"]}}`)
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{
		{T: 900, Type: harnessservice.EventInteractionDone, InteractionID: "9", ToolName: "item/tool/requestUserInput", Status: "answered", Data: data},
	}}
	events, _, _ := runScripted(t, provider)
	if ev := events[0]; ev.Type != "interaction_resolved" || ev.ID != "9" || ev.Status != "answered" || string(ev.Data) != string(data) {
		t.Fatalf("unexpected resolved interaction event: %#v", ev)
	}
}

func TestChatEventFromAgentEventMapsEveryAgentEvent(t *testing.T) {
	input := json.RawMessage(`{"question":"which env?"}`)
	provider := &scriptedProvider{id: harnessservice.ProviderMiniMax, events: []harnessservice.Event{
		{T: 1, Type: harnessservice.EventInputAccepted, Status: "ack"},
		{T: 2, Type: harnessservice.EventSystem, Subtype: "init", Data: json.RawMessage(`{"a":1}`)},
		{T: 7, Type: harnessservice.EventInteractionRequest, InteractionID: "9", ToolName: "question", Input: input},
		{T: 10, Type: harnessservice.EventCollaboration, ItemID: "subagent", ToolName: "Researcher", Data: json.RawMessage(`{"plain":true}`)},
		{T: 11, Type: harnessservice.EventProviderNative, Native: &harnessservice.NativeEnvelope{Method: "thread/started"}},
		{T: 12, Type: harnessservice.EventUsageUpdated, Usage: json.RawMessage(`{"input_tokens":1}`)},
		{T: 13, Type: harnessservice.EventQuotaUpdated, Quota: &harnessservice.Quota{Window: harnessservice.QuotaWindowWeekly}},
		{T: 14, Type: harnessservice.EventRunInterrupted},
		{T: 15, Type: harnessservice.EventError, Message: "transient"},
	}}
	events, _, _ := runScripted(t, provider)
	byTime := map[int64]servicechat.Event{}
	for _, ev := range events {
		byTime[ev.T] = ev
	}
	check := func(at int64, ok func(servicechat.Event) bool) {
		t.Helper()
		if ev, found := byTime[at]; !found || !ok(ev) {
			t.Fatalf("event %d mapped to %#v", at, ev)
		}
	}
	check(1, func(e servicechat.Event) bool {
		return e.Type == "provider_event" && e.Name == string(harnessservice.EventInputAccepted)
	})
	check(2, func(e servicechat.Event) bool {
		return e.Type == "system" && e.Subtype == "init" && string(e.Data) == `{"a":1}`
	})
	check(7, func(e servicechat.Event) bool {
		return e.Type == "interaction_request" && e.ID == "9" && e.Name == "question" && string(e.Input) == string(input)
	})
	check(10, func(e servicechat.Event) bool {
		return e.Type == "collaboration" && e.ID == "subagent" && e.Name == "Researcher"
	})
	check(11, func(e servicechat.Event) bool { return e.Type == "provider_event" && e.Name == "thread/started" })
	check(12, func(e servicechat.Event) bool {
		return e.Type == "usage_update" && string(e.Usage) == `{"input_tokens":1}`
	})
	check(14, func(e servicechat.Event) bool { return e.Type == "turn_status" && e.Status == "interrupted" })
	check(15, func(e servicechat.Event) bool { return e.Type == "error" && e.Message == "transient" })
	if _, found := byTime[13]; found {
		t.Fatal("a quota observation became a chat event")
	}
}
