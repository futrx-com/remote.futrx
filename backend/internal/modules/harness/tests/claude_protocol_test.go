package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// claudeDecoder decodes Claude's stream-json lines through its adapter's
// protocol, as a run does.
type claudeDecoder struct {
	t        *testing.T
	protocol adapter.Protocol
}

// claudeNewDecoder returns the protocol of a run of req.
func claudeNewDecoder(t *testing.T, req service.RunRequest) *claudeDecoder {
	t.Helper()
	return &claudeDecoder{t: t, protocol: claude.Adapter{}.NewProtocol(adapter.Run{Request: req})}
}

// decode returns the events of line, failing the test when it is not JSON.
func (d *claudeDecoder) decode(line string) []adapter.Event {
	d.t.Helper()
	output, err := d.protocol.Decode([]byte(line))
	if err != nil {
		d.t.Fatalf("Decode(%s) = %v", line, err)
	}
	for _, event := range output.Events {
		if err := event.Validate(); err != nil {
			d.t.Fatalf("Decode(%s) produced an invalid event: %v", line, err)
		}
	}
	return output.Events
}

// claudeContents returns the chat events among events.
func claudeContents(events []adapter.Event) []service.Event {
	var contents []service.Event
	for _, event := range events {
		if event.Kind == adapter.EventContent {
			contents = append(contents, *event.Content)
		}
	}
	return contents
}

// Claude takes the prompt on stdin and nothing during the turn.
func TestClaudeProtocolSendsThePromptAndTakesNoInput(t *testing.T) {
	protocol := claude.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{Prompt: "hello"}})
	output, err := protocol.Start()
	if err != nil || len(output.Writes) != 1 || string(output.Writes[0]) != "hello" || !output.CloseInput {
		t.Fatalf("Start() = %+v, %v", output, err)
	}
	if _, err := protocol.Send(adapter.Input{Kind: adapter.InputInterrupt}); !errors.Is(err, adapter.ErrInputUnsupported) {
		t.Fatalf("Send(interrupt) = %v, want ErrInputUnsupported, so the run is signalled", err)
	}
}

func TestClaudeProtocolMapsTextDelta(t *testing.T) {
	events := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1"}).decode(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"hello"}}}`)
	contents := claudeContents(events)
	if len(events) != 1 || len(contents) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if contents[0].Type != service.EventAssistantTextDelta || contents[0].Text != "hello" || contents[0].ConversationID != "chat-1" {
		t.Fatalf("unexpected event: %#v", contents[0])
	}
}

func TestClaudeProtocolMapsSessionAndComplete(t *testing.T) {
	events := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1"}).decode(`{"type":"result","session_id":"session-1","model":"sonnet","usage":{"input_tokens":1}}`)
	if len(events) != 2 {
		t.Fatalf("expected session and completion events, got %d", len(events))
	}
	if events[0].Kind != adapter.EventSessionIdentified || events[0].SessionID != "session-1" || events[0].Model != "sonnet" {
		t.Fatalf("unexpected session event: %#v", events[0])
	}
	if events[1].Kind != adapter.EventTurnCompleted || events[1].Usage == nil ||
		string(events[1].Usage.Raw()) != `{"schema_version":1,"input_tokens":1,"model":"sonnet"}` {
		t.Fatalf("unexpected completion event: %#v", events[1])
	}
}

// A resumed session is already known, so only a new one is reported.
func TestClaudeProtocolReportsOnlyANewSession(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{ResumeID: "session-1"})
	if events := decoder.decode(`{"type":"system","subtype":"init","session_id":"session-1"}`); len(events) != 1 || events[0].Kind != adapter.EventContent {
		t.Fatalf("resumed session reported again: %#v", events)
	}
	if events := decoder.decode(`{"type":"system","subtype":"init","session_id":"fork-1","model":"claude-opus-5"}`); events[0].Kind != adapter.EventSessionIdentified ||
		events[0].SessionID != "fork-1" || events[0].Model != "claude-opus-5" {
		t.Fatalf("forked session = %#v", events)
	}
}

// The result line is the only place any provider reports a price, so the
// protocol must lift cost, duration and turn count out of it alongside
// tokens.
func TestClaudeProtocolNormalizesResultUsageWithReportedCost(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1"})
	decoder.decode(`{"type":"system","subtype":"init","session_id":"s1","model":"claude-sonnet-4-5"}`)
	events := decoder.decode(`{"type":"result","subtype":"success","session_id":"s1",` +
		`"total_cost_usd":0.0731,"duration_ms":8421,"num_turns":4,` +
		`"usage":{"input_tokens":120,"output_tokens":340,` +
		`"cache_read_input_tokens":5600,"cache_creation_input_tokens":78}}`)
	if len(events) != 1 || events[0].Kind != adapter.EventTurnCompleted || events[0].Usage == nil {
		t.Fatalf("unexpected events: %#v", events)
	}
	usage := *events[0].Usage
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

// A run that ends in an error still burned tokens; the failure carries them
// so operators can see the spend even though the ledger does not bill it.
func TestClaudeProtocolKeepsUsageOnFailedResult(t *testing.T) {
	events := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1", Model: "claude-opus-4-5"}).decode(
		`{"type":"result","is_error":true,"result":"boom","usage":{"input_tokens":9,"output_tokens":2}}`)
	if len(events) != 1 || events[0].Kind != adapter.EventFailed || events[0].Usage == nil {
		t.Fatalf("unexpected events: %#v", events)
	}
	if usage := *events[0].Usage; usage.InputTokens != 9 || usage.OutputTokens != 2 || usage.Model != "claude-opus-4-5" {
		t.Fatalf("unexpected usage: %#v", usage)
	}
}

func TestClaudeProtocolMapsClaudeResultErrorAsFailure(t *testing.T) {
	events := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1"}).decode(`{"type":"result","is_error":true,"result":"Failed to authenticate","usage":{"input_tokens":0}}`)
	if len(events) != 1 || events[0].Kind != adapter.EventFailed || events[0].Message != "Failed to authenticate" || events[0].Err != nil {
		t.Fatalf("unexpected failure event: %#v", events)
	}
	// A failed result without text says what its errors say.
	events = claudeNewDecoder(t, service.RunRequest{}).decode(`{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["No conversation found with session ID: s1"]}`)
	if events[0].Message != "No conversation found with session ID: s1" {
		t.Fatalf("failure without text = %#v", events)
	}
}

// What the assistant message before a failed result says types the
// failure: a missing login, a usage limit, or a full context window.
func TestClaudeProtocolTypesFailuresTheAssistantExplains(t *testing.T) {
	for code, want := range map[string]error{
		"authentication_failed": adapter.ErrNotSignedIn,
		"rate_limit":            adapter.ErrRateLimited,
	} {
		decoder := claudeNewDecoder(t, service.RunRequest{})
		decoder.decode(`{"type":"assistant","uuid":"a1","error":"` + code + `","message":{"content":[{"type":"text","text":"failed"}]}}`)
		events := decoder.decode(`{"type":"result","is_error":true,"result":"failed"}`)
		if events[0].Kind != adapter.EventFailed || !errors.Is(events[0].Err, want) {
			t.Fatalf("%s: failure = %#v, want %v", code, events, want)
		}
	}
	events := claudeNewDecoder(t, service.RunRequest{}).decode(`{"type":"assistant","error":"prompt_too_long","message":{"content":[]}}`)
	if events[0].Kind != adapter.EventFailed || !errors.Is(events[0].Err, service.ErrContextLimit) || events[0].Message != "Prompt is too long" {
		t.Fatalf("full context = %#v", events)
	}
	events = claudeNewDecoder(t, service.RunRequest{}).decode(`{"type":"result","is_error":true,"terminal_reason":"prompt_too_long","result":"Prompt is too long"}`)
	if !errors.Is(events[0].Err, service.ErrContextLimit) {
		t.Fatalf("full context at the result = %#v", events)
	}
}

func TestClaudeProtocolMapsToolLifecycle(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1"})
	start := claudeContents(decoder.decode(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"tool-1","name":"Bash","input":{"cmd":"go test ./..."}}]}}`))
	if len(start) != 1 || start[0].Type != service.EventToolStarted || start[0].ItemID != "tool-1" || start[0].ToolName != "Bash" {
		t.Fatalf("unexpected start event: %#v", start)
	}
	end := claudeContents(decoder.decode(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"tool-1","content":[{"type":"text","text":"ok"}]}]}}`))
	if len(end) != 1 || end[0].Type != service.EventToolCompleted || end[0].ItemID != "tool-1" || end[0].Output != "ok" {
		t.Fatalf("unexpected end event: %#v", end)
	}
	reasoning := claudeContents(decoder.decode(`{"type":"assistant","message":{"content":[{"type":"thinking","text":"hmm"}]}}`))
	if len(reasoning) != 1 || reasoning[0].Type != service.EventReasoningDelta || reasoning[0].Text != "hmm" {
		t.Fatalf("unexpected reasoning: %#v", reasoning)
	}
	system := claudeContents(decoder.decode(`{"type":"system","subtype":"status","message":{"status":"requesting"}}`))
	if len(system) != 1 || system[0].Type != service.EventSystem || system[0].Subtype != "status" {
		t.Fatalf("unexpected system notice: %#v", system)
	}
}

func TestClaudeProtocolReturnsJSONErrors(t *testing.T) {
	if _, err := (claude.Adapter{}).NewProtocol(adapter.Run{}).Decode([]byte(`not json`)); err == nil {
		t.Fatal("expected JSON parse error")
	}
}

func TestClaudeCompletionCarriesOnlyLastMainThreadContext(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{})
	var events []adapter.Event
	for _, line := range []string{
		`{"type":"assistant","message":{"usage":{"input_tokens":100,"output_tokens":10}}}`,
		`{"type":"assistant","message":{"usage":{"input_tokens":7,"cache_read_input_tokens":9,"cache_creation_input_tokens":5,"output_tokens":3}}}`,
		`{"type":"assistant","parent_tool_use_id":"child","message":{"usage":{"input_tokens":400}}}`,
		`{"type":"result","usage":{"input_tokens":7000,"output_tokens":300}}`,
	} {
		events = decoder.decode(line)
	}
	if len(events) != 1 || events[0].ContextTokens != 24 {
		t.Fatalf("wrong context at completion: %+v", events)
	}
}

// TestClaudeProtocolTaskNotificationOnResume replays the two results Claude
// Code 2.1.346 emits when it reports an unfinished background shell on resume.
// Only the answer to the prompt may start the runner's exit timer.
func TestClaudeProtocolTaskNotificationOnResume(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{ResumeID: "s1"})
	lifecycle := adapter.NewLifecycle(claude.Adapter{}.Manifest().Features.Turns)
	if err := lifecycle.Sent(adapter.Input{Kind: adapter.InputTurn, Message: adapter.TextMessage("check job")}); err != nil {
		t.Fatal(err)
	}
	observe := func(line string) {
		t.Helper()
		for _, event := range decoder.decode(line) {
			if _, err := lifecycle.Observe(event); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, line := range []string{
		`{"type":"system","subtype":"task_notification","status":"stopped","reason":"unfinished_at_resume"}`,
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"result","subtype":"success","origin":{"kind":"task-notification"},"num_turns":0,"is_error":false,"result":""}`,
		`{"type":"system","subtype":"init","session_id":"s1"}`,
		`{"type":"assistant","uuid":"answer","message":{"content":[{"type":"text","text":"Done."}]}}`,
	} {
		observe(line)
		if lifecycle.Settled() {
			t.Fatalf("premature completion after %s", line)
		}
	}
	observe(`{"type":"result","subtype":"success","num_turns":2,"result":"Done."}`)
	outcome := lifecycle.Exited(nil)
	if outcome.Result != adapter.ResultCompleted || outcome.Turns != 1 || outcome.Last.Checkpoint != "answer" {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
}

// TestClaudeProtocolZeroTurnResults keeps local commands and failures visible.
func TestClaudeProtocolZeroTurnResults(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{})
	if events := decoder.decode(`{"type":"result","subtype":"success","local_command":"model","num_turns":0,"result":"Current model: Opus"}`); len(events) != 1 || events[0].Kind != adapter.EventTurnCompleted {
		t.Fatalf("lost local command: %+v", events)
	}
	if events := decoder.decode(`{"type":"result","is_error":true,"num_turns":0,"origin":{"kind":"task-notification"},"result":"failed"}`); len(events) != 1 || events[0].Kind != adapter.EventFailed {
		t.Fatalf("lost failure: %+v", events)
	}
}

// TestClaudeProtocolFollowUpStartsBeforeText checks that the runner sees
// a new request even while Claude is still waiting for its first token.
func TestClaudeProtocolFollowUpStartsBeforeText(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{})
	decoder.decode(`{"type":"result","subtype":"success","num_turns":1,"result":"First answer"}`)
	decoder.decode(`{"type":"system","subtype":"task_notification","status":"completed"}`)
	const requesting = `{"type":"system","subtype":"status","status":"requesting"}`
	events := decoder.decode(requesting)
	if len(events) != 2 || events[0].Kind != adapter.EventTurnStarted || events[0].Origin != adapter.OriginAgent ||
		events[1].Kind != adapter.EventContent || events[1].Content.Type != service.EventSystem {
		t.Fatalf("follow-up request = %+v", events)
	}
	if events := decoder.decode(requesting); len(events) != 1 || events[0].Kind != adapter.EventContent {
		t.Fatalf("repeated status opened another turn: %+v", events)
	}
}

// claudeUsage returns the last usage the events report, and how many did.
func claudeUsage(t *testing.T, events []adapter.Event) (service.Usage, int) {
	t.Helper()
	var usage service.Usage
	reports := 0
	for _, event := range claudeContents(events) {
		if event.Type != service.EventUsageUpdated {
			continue
		}
		var ok bool
		if usage, ok = service.ParseUsage(event.Usage); !ok {
			t.Fatalf("usage event without usage: %+v", event)
		}
		reports++
	}
	return usage, reports
}

// An interrupted turn gets no result line, so what its messages reported is
// all that is known. Each line of a message repeats the message's usage.
func TestClaudeProtocolCountsEachMessageOnceWhileATurnRuns(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{ConversationID: "chat-1", Model: "sonnet"})
	var events []adapter.Event
	for _, line := range []string{
		`{"type":"stream_event","event":{"type":"message_start","message":{"id":"m1"}}}`,
		`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_read_input_tokens":5,"output_tokens":1},"content":[{"type":"text","text":"a"}]}}`,
		`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"cache_read_input_tokens":5,"output_tokens":1},"content":[{"type":"tool_use","id":"t","name":"Read"}]}}`,
		`{"type":"stream_event","event":{"type":"message_delta","usage":{"output_tokens":20}}}`,
		`{"type":"stream_event","event":{"type":"message_stop"}}`,
		`{"type":"assistant","parent_tool_use_id":"t","message":{"id":"m2","usage":{"input_tokens":100,"output_tokens":7},"content":[]}}`,
	} {
		events = append(events, decoder.decode(line)...)
	}
	usage, reports := claudeUsage(t, events)
	if usage.InputTokens != 110 || usage.CacheReadTokens != 5 || usage.OutputTokens != 27 || usage.Model != "sonnet" {
		t.Fatalf("usage = %+v", usage)
	}
	if reports != 3 {
		t.Fatalf("usage reports = %d, want one per change", reports)
	}

	failed := decoder.decode(`{"type":"result","is_error":true,"result":"boom","usage":{"input_tokens":0,"output_tokens":0}}`)
	if got := failed[len(failed)-1].Usage; got == nil || got.TotalTokens() != 142 {
		t.Fatalf("failed turn usage = %+v", got)
	}
	// The next turn of the process starts from nothing.
	next := decoder.decode(`{"type":"result","is_error":true,"result":"boom"}`)
	if got := next[len(next)-1].Usage; got == nil || got.TokensReported {
		t.Fatalf("next turn usage = %+v", got)
	}
}

func TestClaudeProtocolResultReplacesWhatMessagesReported(t *testing.T) {
	decoder := claudeNewDecoder(t, service.RunRequest{})
	decoder.decode(`{"type":"assistant","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":1},"content":[]}}`)
	events := decoder.decode(`{"type":"result","usage":{"input_tokens":10,"output_tokens":20}}`)
	if got := events[len(events)-1].Usage; got.InputTokens != 10 || got.OutputTokens != 20 {
		t.Fatalf("usage = %+v", got)
	}
}
