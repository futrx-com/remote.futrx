package tests

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// antigravityProtocol returns agy's protocol for one run of prompt.
func antigravityProtocol(req service.RunRequest, prompt string) adapter.Protocol {
	return antigravity.Adapter{}.NewProtocol(adapter.Run{Request: req, Message: adapter.TextMessage(prompt)})
}

// antigravityDecodeAll feeds lines to protocol and returns every event.
func antigravityDecodeAll(t *testing.T, protocol adapter.Protocol, lines ...string) []adapter.Event {
	t.Helper()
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

// TestAntigravityStartSendsThePromptOnStdin checks that the prompt, however
// large, travels whole as one stream-json user event and the input closes.
func TestAntigravityStartSendsThePromptOnStdin(t *testing.T) {
	prompt := "first" + strings.Repeat("λ", 100000) + "last"
	output, err := antigravityProtocol(service.RunRequest{}, prompt).Start()
	if err != nil || !output.CloseInput || len(output.Writes) != 1 {
		t.Fatalf("Start() = %+v, %v", output, err)
	}
	var input struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(output.Writes[0], &input); err != nil || input.Event != "user" || input.Message.Content != prompt {
		t.Fatal("the prompt changed on its way to stdin")
	}
}

// TestAntigravityDecodeRunsATurn checks a whole tracked turn: the session,
// input acceptance once, a tool's start and completion, streamed text without
// the result repeating it, and completion, as the Lifecycle sees them.
func TestAntigravityDecodeRunsATurn(t *testing.T) {
	p := antigravityProtocol(service.RunRequest{TrackInputAcceptance: true, Model: "gemini-3-pro"}, "hi")
	events := antigravityDecodeAll(t, p,
		`{"event":"init","conversation_id":"native"}`,
		`{"event":"step_update","step_update":{"conversation_id":"native","step_index":0,"state":"DONE","step_type":"user_input"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"native","step_index":1,"state":"DONE","step_type":"tool","tool_name":"run_command","tool_info":{"name":"run_command","parameters":{"CommandLine":"tests"},"output":"passed"}}}`,
		`{"event":"step_update","step_update":{"conversation_id":"native","step_index":2,"state":"ACTIVE","step_type":"agent_response","text_delta":"hello"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"native","step_index":2,"state":"DONE","step_type":"agent_response","text_delta":"\n"}}`,
		`{"event":"result","result":{"conversation_id":"native","status":"SUCCESS","response":"hello\n"}}`,
	)
	lifecycle := adapter.NewLifecycle(antigravity.Adapter{}.Manifest().Features.Turns)
	if err := lifecycle.Sent(adapter.Input{Kind: adapter.InputTurn, Message: adapter.TextMessage("hi")}); err != nil {
		t.Fatal(err)
	}
	text, accepted, started, finished := "", 0, 0, 0
	for _, event := range events {
		if _, err := lifecycle.Observe(event); err != nil {
			t.Fatalf("Observe(%s) = %v", event.Kind, err)
		}
		if event.Kind != adapter.EventContent {
			continue
		}
		if event.Content.Native == nil || len(event.Content.Raw) == 0 {
			t.Fatal("a chat event lost its native payload")
		}
		switch event.Content.Type {
		case service.EventInputAccepted:
			accepted++
		case service.EventToolStarted:
			started++
			if event.Content.ItemID != "native:1" || string(event.Content.Input) != `{"CommandLine":"tests"}` {
				t.Fatalf("tool start = %+v", event.Content)
			}
		case service.EventToolCompleted:
			finished++
			if event.Content.Output != "passed" {
				t.Fatalf("tool output = %q", event.Content.Output)
			}
		case service.EventAssistantTextDelta:
			text += event.Content.Text
		}
	}
	outcome := lifecycle.Exited(nil)
	if text != "hello\n" || accepted != 1 || started != 1 || finished != 1 {
		t.Fatalf("text=%q accepted=%d tools=%d/%d", text, accepted, started, finished)
	}
	if outcome.Result != adapter.ResultCompleted || outcome.SessionID != "native" || outcome.Last.Usage.Model != "gemini-3-pro" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// TestAntigravityDecodeFailures checks agy 1.5.29's real not-signed-in
// result, an echoed context-limit error kept out of the reply, a cancelled
// turn, an unknown event, and that input after the prompt is refused.
func TestAntigravityDecodeFailures(t *testing.T) {
	signIn := antigravityDecodeAll(t, antigravityProtocol(service.RunRequest{}, "hi"),
		`{"event":"result","result":{"conversation_id":"","status":"ERROR","response":"","error":"authentication failed or timed out","duration_seconds":0,"num_turns":0,"usage":{"input_tokens":0,"output_tokens":0,"thinking_tokens":0,"cache_read_tokens":0,"total_tokens":0},"finished_reason":"error"}}`)
	if len(signIn) != 1 || signIn[0].Kind != adapter.EventFailed || !errors.Is(signIn[0].Err, adapter.ErrNotSignedIn) {
		t.Fatalf("sign-in failure = %+v", signIn)
	}

	limit := antigravityDecodeAll(t, antigravityProtocol(service.RunRequest{}, "hi"),
		`{"event":"result","result":{"status":"ERROR","error":"prompt is too long","response":"prompt is too long"}}`)
	if len(limit) != 1 || limit[0].Kind != adapter.EventFailed || !errors.Is(limit[0].Err, service.ErrContextLimit) || limit[0].Message != "prompt is too long" {
		t.Fatalf("context failure = %+v", limit)
	}

	cancelled := antigravityDecodeAll(t, antigravityProtocol(service.RunRequest{}, "hi"), `{"event":"result","result":{"status":"CANCELED"}}`)
	if len(cancelled) != 1 || cancelled[0].Kind != adapter.EventTurnCompleted || !cancelled[0].Interrupted {
		t.Fatalf("cancelled = %+v", cancelled)
	}

	unknown := antigravityDecodeAll(t, antigravityProtocol(service.RunRequest{}, "hi"), `{"event":"heartbeat"}`)
	if len(unknown) != 1 || unknown[0].Content == nil || unknown[0].Content.Type != service.EventProviderNative {
		t.Fatalf("unknown event = %+v", unknown)
	}
	if _, err := antigravityProtocol(service.RunRequest{}, "hi").Send(adapter.Input{Kind: adapter.InputInterrupt}); !errors.Is(err, adapter.ErrInputUnsupported) {
		t.Fatalf("Send() = %v, want ErrInputUnsupported so an interrupt becomes a signal", err)
	}
}
