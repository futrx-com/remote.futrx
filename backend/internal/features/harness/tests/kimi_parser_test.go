package tests

import (
	"encoding/json"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Representative kimi-code stream-json output for a tool-using turn:
// assistant line(s), a tool result line, and a trailing meta resume-hint line.
func TestKimiParserToolUsingTurn(t *testing.T) {
	p := kimi.NewParser(service.RunRequest{ConversationID: "conv1"})
	lines := []string{
		`{"role":"assistant","content":"Let me check.","tool_calls":[{"type":"function","id":"tc_1","function":{"name":"Shell","arguments":"{\"command\":\"ls\"}"}}]}`,
		`{"role":"tool","tool_call_id":"tc_1","content":"file1.py\nfile2.py"}`,
		`{"role":"assistant","content":"There are two Python files."}`,
		`{"role":"meta","type":"session.resume_hint","session_id":"session_abc","command":"kimi -r session_abc","content":"To resume this session: kimi -r session_abc"}`,
	}

	var got []service.Event
	for _, line := range lines {
		evs, err := p.ParseLine([]byte(line))
		if err != nil {
			t.Fatalf("ParseLine(%s): %v", line, err)
		}
		got = append(got, evs...)
	}

	want := []service.EventType{
		service.EventAssistantTextDelta, // "Let me check."
		service.EventToolStarted,        // Shell tool_call
		service.EventToolCompleted,      // tool result
		service.EventAssistantTextDelta, // "There are two Python files."
		service.EventSessionUpdated,     // session_abc
		service.EventRunCompleted,       // meta line marks completion
	}
	if len(got) != len(want) {
		t.Fatalf("event count = %d, want %d: %+v", len(got), len(want), got)
	}
	for i, w := range want {
		if got[i].Type != w {
			t.Fatalf("event[%d].Type = %s, want %s", i, got[i].Type, w)
		}
	}

	if got[0].Text != "Let me check." {
		t.Errorf("assistant text = %q", got[0].Text)
	}
	if got[1].ToolName != "Shell" || got[1].ItemID != "tc_1" {
		t.Errorf("tool start = %q id=%q", got[1].ToolName, got[1].ItemID)
	}
	// arguments is a JSON-encoded string upstream; it must survive as valid JSON.
	var input map[string]string
	if err := json.Unmarshal(got[1].Input, &input); err != nil {
		t.Fatalf("tool input not valid JSON: %v (raw=%s)", err, got[1].Input)
	}
	if input["command"] != "ls" {
		t.Errorf("tool input command = %q", input["command"])
	}
	if got[2].ItemID != "tc_1" || got[2].Output != "file1.py\nfile2.py" {
		t.Errorf("tool result id=%q output=%q", got[2].ItemID, got[2].Output)
	}
	if got[4].SessionID != "session_abc" {
		t.Errorf("session id = %q", got[4].SessionID)
	}
}

// A tool-only assistant line (no content) must not emit an empty text event.
func TestKimiParserToolOnlyAssistant(t *testing.T) {
	p := kimi.NewParser(service.RunRequest{ConversationID: "c"})
	evs, err := p.ParseLine([]byte(`{"role":"assistant","tool_calls":[{"type":"function","id":"t1","function":{"name":"Read","arguments":"{}"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Type != service.EventToolStarted {
		t.Fatalf("got %+v, want a single tool-started event", evs)
	}
}

// The session id must only be reported once even if a resume id was supplied.
func TestKimiParserSuppressesKnownSession(t *testing.T) {
	p := kimi.NewParser(service.RunRequest{ConversationID: "c", ResumeID: "session_known"})
	evs, err := p.ParseLine([]byte(`{"role":"meta","type":"session.resume_hint","session_id":"session_known"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 || evs[0].Type != service.EventRunCompleted {
		t.Fatalf("got %+v, want only run-completed (no duplicate session.updated)", evs)
	}
}

// kimi-code reports no tokens today, so a completed run must still name the
// model while leaving every token bucket and the cost unknown.
func TestKimiParserRunCompletedCarriesModelWithoutTokens(t *testing.T) {
	p := kimi.NewParser(service.RunRequest{ConversationID: "c", Model: "kimi-k2-turbo"})
	evs, err := p.ParseLine([]byte(`{"role":"meta","type":"session.resume_hint","session_id":"s1"}`))
	if err != nil {
		t.Fatal(err)
	}
	completed := evs[len(evs)-1]
	if completed.Type != service.EventRunCompleted {
		t.Fatalf("last event = %s, want run completed", completed.Type)
	}
	usage, ok := service.ParseUsage(completed.Usage)
	if !ok {
		t.Fatalf("usage not parsed from %s", completed.Usage)
	}
	if usage.Model != "kimi-k2-turbo" {
		t.Fatalf("model = %q", usage.Model)
	}
	if usage.TotalTokens() != 0 || usage.CostUSD != nil {
		t.Fatalf("expected unknown tokens and cost, got %#v", usage)
	}
}

// If a future kimi-code release starts emitting a usage object on any line,
// the parser forwards it rather than silently dropping the counts.
func TestKimiParserForwardsUsageObjectWhenPresent(t *testing.T) {
	p := kimi.NewParser(service.RunRequest{ConversationID: "c"})
	if _, err := p.ParseLine([]byte(
		`{"role":"assistant","content":"hi","model":"kimi-k2","usage":{"prompt_tokens":11,"completion_tokens":5}}`,
	)); err != nil {
		t.Fatal(err)
	}
	evs, err := p.ParseLine([]byte(`{"role":"meta","type":"session.resume_hint","session_id":"s1"}`))
	if err != nil {
		t.Fatal(err)
	}
	usage, ok := service.ParseUsage(evs[len(evs)-1].Usage)
	if !ok || usage.InputTokens != 11 || usage.OutputTokens != 5 || usage.Model != "kimi-k2" {
		t.Fatalf("unexpected usage: %#v (ok=%t)", usage, ok)
	}
}
