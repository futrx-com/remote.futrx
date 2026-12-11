package tests

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// kimiVersionLine is the first line `kimi -p` 2.7.3 prints in stream-json.
const kimiVersionLine = `{"role":"meta","type":"system.version","version":"2.7.3"}`

// kimiDecode feeds lines to a new protocol of req and returns its events.
func kimiDecode(t *testing.T, req service.RunRequest, lines ...string) []adapter.Event {
	t.Helper()
	protocol := kimi.Adapter{}.NewProtocol(adapter.Run{Request: req})
	var events []adapter.Event
	for _, line := range lines {
		output, err := protocol.Decode([]byte(line))
		if err != nil {
			t.Fatalf("Decode(%s) = %v", line, err)
		}
		events = append(events, output.Events...)
	}
	return events
}

// kimiEventKinds names each event: its content type, or its kind.
func kimiEventKinds(events []adapter.Event) []string {
	var kinds []string
	for _, event := range events {
		if event.Kind == adapter.EventContent {
			kinds = append(kinds, string(event.Content.Type))
		} else {
			kinds = append(kinds, string(event.Kind))
		}
	}
	return kinds
}

// Representative kimi stream-json output for a tool-using turn: the
// version line, assistant lines, a tool result line, and a trailing meta
// resume-hint line, which completes the turn.
func TestKimiProtocolToolUsingTurn(t *testing.T) {
	events := kimiDecode(t, service.RunRequest{ConversationID: "conv1"},
		kimiVersionLine,
		`{"role":"assistant","content":"Let me check.","tool_calls":[{"type":"function","id":"tc_1","function":{"name":"Shell","arguments":"{\"command\":\"ls\"}"}}]}`,
		`{"role":"tool","tool_call_id":"tc_1","content":"file1.py\nfile2.py"}`,
		`{"role":"assistant","content":[{"type":"text","text":"There are two "},{"type":"text","text":"Python files."}]}`,
		`{"role":"meta","type":"session.resume_hint","session_id":"session_abc","command":"kimi -r session_abc","content":"To resume this session: kimi -r session_abc"}`,
	)
	want := []string{
		string(service.EventAssistantTextDelta), string(service.EventToolStarted), string(service.EventToolCompleted),
		string(service.EventAssistantTextDelta), string(adapter.EventSessionIdentified), string(adapter.EventTurnCompleted),
	}
	if got := kimiEventKinds(events); !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	text, tool, result := events[0].Content, events[1].Content, events[2].Content
	if text.Text != "Let me check." || text.ItemKind != service.ItemMessage || text.Provider != service.ProviderKimi || text.ConversationID != "conv1" || len(text.Raw) == 0 {
		t.Errorf("assistant text = %+v", text)
	}
	if tool.ToolName != "Shell" || tool.ItemID != "tc_1" || tool.ItemKind != service.ItemToolCall {
		t.Errorf("tool start = %+v", tool)
	}
	// The arguments are a JSON-encoded string upstream; they stay valid JSON.
	var input map[string]string
	if err := json.Unmarshal(tool.Input, &input); err != nil || input["command"] != "ls" {
		t.Errorf("tool input = %s, %v", tool.Input, err)
	}
	if result.ItemID != "tc_1" || result.Output != "file1.py\nfile2.py" {
		t.Errorf("tool result = %+v", result)
	}
	if events[3].Content.Text != "There are two Python files." {
		t.Errorf("block text = %q", events[3].Content.Text)
	}
	if events[4].SessionID != "session_abc" {
		t.Errorf("session id = %q", events[4].SessionID)
	}
}

// A tool-only assistant line, without content, gives no empty text, and an
// unnamed tool gets a name.
func TestKimiProtocolToolOnlyAssistant(t *testing.T) {
	events := kimiDecode(t, service.RunRequest{ConversationID: "c"},
		`{"role":"assistant","tool_calls":[{"type":"function","id":"t1","function":{"name":" ","arguments":"{}"}}]}`)
	if len(events) != 1 || events[0].Content.Type != service.EventToolStarted || events[0].Content.ToolName != "KimiTool" {
		t.Fatalf("events = %+v, want a single tool start", events)
	}
}

// A session the run resumed is not reported again, and a line that is not
// JSON is an error.
func TestKimiProtocolSuppressesKnownSession(t *testing.T) {
	events := kimiDecode(t, service.RunRequest{ConversationID: "c", ResumeID: "session_known"},
		`{"role":"meta","type":"session.resume_hint","session_id":"session_known"}`)
	if len(events) != 1 || events[0].Kind != adapter.EventTurnCompleted {
		t.Fatalf("events = %+v, want only the turn's completion", events)
	}
	if _, err := (kimi.Adapter{}).NewProtocol(adapter.Run{}).Decode([]byte("not json")); err == nil {
		t.Fatal("Decode(not json) succeeded")
	}
}

// Kimi reports no tokens, so a completed turn still names the requested
// model while leaving every token count and the cost unknown.
func TestKimiProtocolCompletionCarriesModelWithoutTokens(t *testing.T) {
	events := kimiDecode(t, service.RunRequest{ConversationID: "c", Model: "kimi-k2-turbo"},
		`{"role":"meta","type":"session.resume_hint","session_id":"s1"}`)
	completed := events[len(events)-1]
	if completed.Kind != adapter.EventTurnCompleted || completed.Usage == nil {
		t.Fatalf("last event = %+v, want a completion with usage", completed)
	}
	if completed.Usage.Model != "kimi-k2-turbo" || completed.Usage.TotalTokens() != 0 || completed.Usage.CostUSD != nil {
		t.Fatalf("usage = %#v", completed.Usage)
	}
}

// A usage object on any line is kept for the completion rather than
// dropped.
func TestKimiProtocolForwardsUsageObjectWhenPresent(t *testing.T) {
	events := kimiDecode(t, service.RunRequest{ConversationID: "c"},
		`{"role":"assistant","content":"hi","model":"kimi-k2","usage":{"prompt_tokens":11,"completion_tokens":5}}`,
		`{"role":"meta","type":"session.resume_hint","session_id":"s1"}`)
	usage := events[len(events)-1].Usage
	if usage == nil || usage.InputTokens != 11 || usage.OutputTokens != 5 || usage.Model != "kimi-k2" {
		t.Fatalf("usage = %#v", usage)
	}
}

// The prompt is an argument, so the input closes at once; a prompt too
// large for one goes on stdin first.
func TestKimiProtocolStartWritesOnlyALargePrompt(t *testing.T) {
	small, err := kimi.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{Prompt: "hi"}}).Start()
	if err != nil || len(small.Writes) != 0 || !small.CloseInput {
		t.Fatalf("Start(small) = %+v, %v", small, err)
	}
	prompt := strings.Repeat("x", 121<<10)
	large, err := kimi.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{Prompt: prompt}}).Start()
	if err != nil || len(large.Writes) != 1 || string(large.Writes[0]) != prompt || !large.CloseInput {
		t.Fatalf("Start(large) wrote %d chunks, closed %v, %v", len(large.Writes), large.CloseInput, err)
	}
	if _, err := (kimi.Adapter{}).NewProtocol(adapter.Run{}).Send(adapter.Input{Kind: adapter.InputInterrupt}); err != adapter.ErrInputUnsupported {
		t.Fatalf("Send() = %v, want ErrInputUnsupported", err)
	}
}
