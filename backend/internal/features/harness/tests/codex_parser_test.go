package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestCodexParserMapsThreadStarted(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"thread.started","thread_id":"thread-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != service.EventSessionUpdated || events[0].SessionID != "thread-1" || events[0].Provider != service.ProviderCodex {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestCodexParserMapsAgentMessageItemAsDelta(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"item.completed","item":{"id":"msg-1","type":"agent_message","text":"hello"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != service.EventAssistantTextDelta || events[0].Text != "hello" || events[0].ItemKind != service.ItemMessage {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestCodexParserEmitsOnlyNewTextForUpdatedAgentMessage(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	first, err := parser.ParseLine([]byte(`{"type":"item.updated","item":{"id":"msg-1","type":"agent_message","text":"hello"}}`))
	if err != nil {
		t.Fatal(err)
	}
	second, err := parser.ParseLine([]byte(`{"type":"item.completed","item":{"id":"msg-1","type":"agent_message","text":"hello world"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || first[0].Text != "hello" {
		t.Fatalf("unexpected first events: %#v", first)
	}
	if len(second) != 1 || second[0].Text != " world" {
		t.Fatalf("unexpected second events: %#v", second)
	}
}

func TestCodexParserMapsCommandToolLifecycle(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	start, err := parser.ParseLine([]byte(`{"type":"item.started","item":{"id":"cmd-1","type":"command_execution","command":"go test ./...","status":"in_progress"}}`))
	if err != nil {
		t.Fatal(err)
	}
	end, err := parser.ParseLine([]byte(`{"type":"item.completed","item":{"id":"cmd-1","type":"command_execution","command":"go test ./...","aggregated_output":"ok\n","exit_code":0,"status":"completed"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(start) != 1 || start[0].Type != service.EventToolStarted || start[0].ToolName != "Bash" {
		t.Fatalf("unexpected start event: %#v", start)
	}
	if len(end) != 1 || end[0].Type != service.EventToolCompleted || end[0].Output != "ok\n" || end[0].IsError {
		t.Fatalf("unexpected end event: %#v", end)
	}
}

func TestCodexParserMapsTurnCompletedUsage(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"cache_write_input_tokens":2,"output_tokens":4,"reasoning_output_tokens":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != service.EventRunCompleted {
		t.Fatalf("unexpected events: %#v", events)
	}
	if string(events[0].Usage) != `{"schema_version":1,"input_tokens":5,"output_tokens":4,"cache_read_input_tokens":3,"cache_creation_input_tokens":2,"reasoning_output_tokens":2}` {
		t.Fatalf("unexpected usage: %s", events[0].Usage)
	}
}

// Codex never prices a turn, so the normalized payload must carry tokens and
// the model but leave cost unset for the ledger to estimate.
func TestCodexParserTurnCompletedCarriesModelWithoutCost(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1", Model: "gpt-5-codex"})
	events, err := parser.ParseLine([]byte(
		`{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":3,"output_tokens":4}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	usage, ok := service.ParseUsage(events[0].Usage)
	if !ok {
		t.Fatalf("usage not parsed from %s", events[0].Usage)
	}
	if usage.Model != "gpt-5-codex" {
		t.Fatalf("model = %q", usage.Model)
	}
	if usage.CostUSD != nil {
		t.Fatalf("cost = %v, want unknown", *usage.CostUSD)
	}
	if usage.InputTokens != 7 || usage.CacheReadTokens != 3 || usage.OutputTokens != 4 {
		t.Fatalf("unexpected tokens: %#v", usage)
	}
	if usage.TotalTokens() != 14 {
		t.Fatalf("total tokens = %d, want 14", usage.TotalTokens())
	}
}

func TestCodexParserMapsTurnFailed(t *testing.T) {
	parser := codex.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"turn.failed","error":{"message":"bad auth"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != service.EventRunFailed || events[0].Message != "bad auth" || !events[0].IsError {
		t.Fatalf("unexpected events: %#v", events)
	}
}
