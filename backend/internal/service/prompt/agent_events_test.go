package prompt

import (
	"context"
	"encoding/json"
	"testing"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

func TestChatEventFromAgentEventKeepsProviderlessSessionGeneric(t *testing.T) {
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:         123,
		Type:      harness.EventSessionUpdated,
		SessionID: "claude-session",
	})
	if !ok {
		t.Fatal("expected event to map")
	}
	if ev.Type != "session" || ev.SessionID != "claude-session" || ev.Provider != "" || ev.ClaudeSessionID != "" || ev.T != 123 {
		t.Fatalf("unexpected chat event: %#v", ev)
	}
}

func TestEmitAgentEventUsesSelectedProviderWhenAdapterOmitsIt(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Provider: "future-agent",
	})
	if err != nil {
		t.Fatal(err)
	}

	service := &Service{store: store}
	var emitted ChatEvent
	event := withDefaultProvider(harness.Event{
		Type: harness.EventSessionUpdated, SessionID: "future-session",
	}, "future-agent")
	service.emitAgentEvent(ctx, meta.ID, event, func(event ChatEvent) {
		emitted = event
	})

	stored, err := store.Get(ctx, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SessionID("future-agent") != "future-session" || stored.ClaudeSessionID != "" {
		t.Fatalf("stored sessions = %#v, claude = %q", stored.Sessions, stored.ClaudeSessionID)
	}
	if emitted.Provider != "future-agent" || emitted.SessionID != "future-session" || emitted.ClaudeSessionID != "" {
		t.Fatalf("emitted session = %#v", emitted)
	}
}

func TestChatEventFromAgentEventMapsCodexSession(t *testing.T) {
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:         123,
		Type:      harness.EventSessionUpdated,
		Provider:  harness.ProviderCodex,
		SessionID: "codex-thread",
	})
	if !ok {
		t.Fatal("expected event to map")
	}
	if ev.Type != "session" || ev.SessionID != "codex-thread" || ev.CodexSessionID != "codex-thread" || ev.Provider != servicechat.ProviderCodex {
		t.Fatalf("unexpected chat event: %#v", ev)
	}
}

func TestChatEventFromAgentEventPersistsCompletionProvider(t *testing.T) {
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:        123,
		Type:     harness.EventRunCompleted,
		Provider: "future-agent",
		Usage:    json.RawMessage(`{"schema_version":1,"input_tokens":7}`),
	})
	if !ok {
		t.Fatal("expected event to map")
	}
	if ev.Type != "complete" || ev.Provider != "future-agent" ||
		string(ev.Usage) != `{"schema_version":1,"input_tokens":7}` {
		t.Fatalf("unexpected completion event: %#v", ev)
	}
}

func TestChatEventFromAgentEventPersistsTurnStatusProvider(t *testing.T) {
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:        123,
		Type:     harness.EventTurnStatus,
		Provider: harness.ProviderMiniMax,
		Status:   "inProgress",
	})
	if !ok {
		t.Fatal("expected event to map")
	}
	if ev.Type != "turn_status" || ev.Provider != servicechat.Provider(harness.ProviderMiniMax) ||
		ev.Status != "inProgress" {
		t.Fatalf("unexpected turn status event: %#v", ev)
	}
}

func TestChatEventFromAgentEventPreservesMessageIdentity(t *testing.T) {
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:      123,
		Type:   harness.EventAssistantTextDelta,
		ItemID: "message-1",
		Text:   "hello",
	})
	if !ok {
		t.Fatal("expected event to map")
	}
	if ev.Type != "assistant_text" || ev.MessageID != "message-1" || ev.Text != "hello" {
		t.Fatalf("assistant identity was lost: %#v", ev)
	}
}

func TestChatEventFromAgentEventMapsToolLifecycle(t *testing.T) {
	input := json.RawMessage(`{"cmd":"go test ./..."}`)
	start, ok := chatEventFromAgentEvent(harness.Event{
		T:        456,
		Type:     harness.EventToolStarted,
		ItemID:   "tool-1",
		ToolName: "Bash",
		Input:    input,
	})
	if !ok {
		t.Fatal("expected start event to map")
	}
	if start.Type != "tool_use_start" || start.ID != "tool-1" || start.Name != "Bash" || string(start.Input) != string(input) {
		t.Fatalf("unexpected start event: %#v", start)
	}

	end, ok := chatEventFromAgentEvent(harness.Event{
		T:      789,
		Type:   harness.EventToolCompleted,
		ItemID: "tool-1",
		Output: "ok",
	})
	if !ok {
		t.Fatal("expected end event to map")
	}
	if end.Type != "tool_use_end" || end.ID != "tool-1" || end.Output != "ok" || end.IsError {
		t.Fatalf("unexpected end event: %#v", end)
	}
}

func TestChatEventFromAgentEventKeepsRecordedInteractionAnswers(t *testing.T) {
	data := json.RawMessage(`{"answers":{"env":["staging"]}}`)
	ev, ok := chatEventFromAgentEvent(harness.Event{
		T:             900,
		Type:          harness.EventInteractionDone,
		InteractionID: "9",
		ToolName:      "item/tool/requestUserInput",
		Status:        "answered",
		Data:          data,
	})
	if !ok {
		t.Fatal("expected resolved interaction to map")
	}
	if ev.Type != "interaction_resolved" || ev.ID != "9" || ev.Status != "answered" || string(ev.Data) != string(data) {
		t.Fatalf("unexpected resolved interaction event: %#v", ev)
	}
}
