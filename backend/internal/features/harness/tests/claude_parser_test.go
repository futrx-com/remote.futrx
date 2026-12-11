package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestClaudeParserMapsTextDelta(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != service.EventAssistantTextDelta || events[0].Text != "hello" || events[0].ConversationID != "chat-1" {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestClaudeParserMapsSessionAndComplete(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"result","session_id":"session-1","model":"sonnet","usage":{"input_tokens":1}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected session and completion events, got %d", len(events))
	}
	if events[0].Type != service.EventSessionUpdated || events[0].SessionID != "session-1" || events[0].Model != "sonnet" {
		t.Fatalf("unexpected session event: %#v", events[0])
	}
	if events[1].Type != service.EventRunCompleted ||
		string(events[1].Usage) != `{"schema_version":1,"input_tokens":1,"model":"sonnet"}` {
		t.Fatalf("unexpected completion event: %#v", events[1])
	}
}

// The `result` message is the only place any provider reports a price, so the
// parser must lift cost, duration and turn count out of it alongside tokens.
func TestClaudeParserNormalizesResultUsageWithReportedCost(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1"})
	if _, err := parser.ParseLine([]byte(
		`{"type":"system","subtype":"init","session_id":"s1","model":"claude-sonnet-4-5"}`,
	)); err != nil {
		t.Fatal(err)
	}
	events, err := parser.ParseLine([]byte(`{"type":"result","subtype":"success","session_id":"s1",` +
		`"total_cost_usd":0.0731,"duration_ms":8421,"num_turns":4,` +
		`"usage":{"input_tokens":120,"output_tokens":340,` +
		`"cache_read_input_tokens":5600,"cache_creation_input_tokens":78}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != service.EventRunCompleted {
		t.Fatalf("unexpected events: %#v", events)
	}
	usage, ok := service.ParseUsage(events[0].Usage)
	if !ok {
		t.Fatalf("usage not parsed from %s", events[0].Usage)
	}
	if usage.InputTokens != 120 || usage.OutputTokens != 340 ||
		usage.CacheReadTokens != 5600 || usage.CacheWriteTokens != 78 {
		t.Fatalf("unexpected tokens: %#v", usage)
	}
	if usage.CostUSD == nil || *usage.CostUSD != 0.0731 {
		t.Fatalf("cost = %v, want 0.0731", usage.CostUSD)
	}
	if usage.DurationMs != 8421 || usage.Turns != 4 {
		t.Fatalf("duration/turns = %d/%d", usage.DurationMs, usage.Turns)
	}
	if usage.Model != "claude-sonnet-4-5" {
		t.Fatalf("model = %q", usage.Model)
	}
}

// A run that ends in an error still burned tokens; the failure event carries
// them so operators can see the spend even though the ledger does not bill it.
func TestClaudeParserKeepsUsageOnFailedResult(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1", Model: "claude-opus-4-5"})
	events, err := parser.ParseLine([]byte(
		`{"type":"result","is_error":true,"result":"boom","usage":{"input_tokens":9,"output_tokens":2}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != service.EventRunFailed {
		t.Fatalf("unexpected events: %#v", events)
	}
	usage, ok := service.ParseUsage(events[0].Usage)
	if !ok || usage.InputTokens != 9 || usage.OutputTokens != 2 || usage.Model != "claude-opus-4-5" {
		t.Fatalf("unexpected usage: %#v (ok=%t)", usage, ok)
	}
}

func TestClaudeParserMapsClaudeResultErrorAsRunFailed(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1"})
	events, err := parser.ParseLine([]byte(`{"type":"result","is_error":true,"result":"Failed to authenticate","usage":{"input_tokens":0}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("expected failure event, got %d", len(events))
	}
	if events[0].Type != service.EventRunFailed || events[0].Message != "Failed to authenticate" || !events[0].IsError {
		t.Fatalf("unexpected failure event: %#v", events[0])
	}
}

func TestClaudeParserMapsToolLifecycle(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{ConversationID: "chat-1"})
	start, err := parser.ParseLine([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tool-1","name":"Bash","input":{"cmd":"go test ./..."}}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(start) != 1 || start[0].Type != service.EventToolStarted || start[0].ItemID != "tool-1" || start[0].ToolName != "Bash" {
		t.Fatalf("unexpected start event: %#v", start)
	}

	end, err := parser.ParseLine([]byte(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tool-1","content":[{"type":"text","text":"ok"}]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(end) != 1 || end[0].Type != service.EventToolCompleted || end[0].ItemID != "tool-1" || end[0].Output != "ok" {
		t.Fatalf("unexpected end event: %#v", end)
	}
}

func TestClaudeParserReturnsJSONErrors(t *testing.T) {
	parser := claude.NewParser(service.RunRequest{})
	if _, err := parser.ParseLine([]byte(`not json`)); err == nil {
		t.Fatal("expected JSON parse error")
	}
}

func TestClaudeCompletionCarriesOnlyLastMainThreadContext(t *testing.T) {
	p := claude.NewParser(service.RunRequest{})
	var events []service.Event
	for _, line := range []string{
		`{"type":"assistant","message":{"usage":{"input_tokens":100,"output_tokens":10}}}`,
		`{"type":"assistant","message":{"usage":{"input_tokens":7,"cache_read_input_tokens":9,"cache_creation_input_tokens":5,"output_tokens":3}}}`,
		`{"type":"assistant","parent_tool_use_id":"child","message":{"usage":{"input_tokens":400}}}`,
		`{"type":"result","usage":{"input_tokens":7000,"output_tokens":300}}`,
	} {
		var err error
		events, err = p.ParseLine([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 1 || events[0].ContextTokens != 24 {
		t.Fatalf("wrong context at completion: %+v", events)
	}
}
