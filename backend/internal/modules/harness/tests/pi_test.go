package tests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/pi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// piMachine answers the read-only discovery request without credentials.
type piMachine struct{ adapter.Machine }

// Converse checks the probe runs without persisting an empty session.
func (piMachine) Converse(_ context.Context, p adapter.Protocol, args ...string) error {
	out, err := p.Start()
	if err != nil || !slices.Contains(args, "--offline") || !slices.Contains(args, "--no-session") || len(out.Writes) != 1 || !strings.Contains(string(out.Writes[0]), "get_available_models") {
		return errors.New("invalid Pi discovery request")
	}
	out, err = p.Decode([]byte(`{"type":"response","command":"get_available_models","success":true,"data":{"models":[{"provider":"one","id":"org/model","name":"Demo","contextWindow":64000,"input":["text","image"],"headers":{"token":"private"}},{"provider":"two","id":"org/model"}]}}`))
	if err != nil || !out.CloseInput {
		return errors.New("Pi discovery did not complete")
	}
	return nil
}

func TestPiCatalogAndLaunch(t *testing.T) {
	a := pi.Adapter{}
	caps, err := a.Capabilities(t.Context(), adapter.Login{Machine: piMachine{}})
	if err != nil || caps.Source != service.CapabilitySourceLive || len(caps.Models) != 3 || caps.Models[1].ID != "one/org/model" || caps.Models[2].ID != "two/org/model" || caps.Models[1].ContextWindowTokens != 64000 {
		t.Fatalf("catalog: %+v %v", caps, err)
	}
	if data, _ := json.Marshal(caps); strings.Contains(string(data), "private") {
		t.Fatal("exposed provider headers")
	}
	fallback, err := a.Capabilities(t.Context(), adapter.Login{})
	if !errors.Is(err, adapter.ErrNotSignedIn) || fallback.Source != service.CapabilitySourceFallback || len(fallback.Models) != 1 {
		t.Fatalf("fallback: %+v %v", fallback, err)
	}
	req := service.RunRequest{ResumeID: "01a27c32-98ba-75fb-981f-22d789ba8394", Prompt: "private prompt"}
	run := adapter.Run{Request: req}
	spec, err := a.Launch(run, adapter.LaunchContext{Scope: adapter.ScopeProject})
	if err != nil || !slices.Contains(spec.Args, req.ResumeID) || !slices.Contains(spec.Args, "--offline") || !slices.Contains(spec.Args, "--no-approve") || slices.Contains(spec.Args, req.Prompt) {
		t.Fatalf("launch: %+v %v", spec, err)
	}
	for _, id := range []string{"01a27", "/tmp/session.jsonl", "--continue"} {
		run.Request.ResumeID = id
		if _, err := a.Launch(run, adapter.LaunchContext{}); !errors.Is(err, service.ErrSessionNotFound) {
			t.Fatalf("accepted unsafe session %q", id)
		}
	}
}

// piDecode feeds a single RPC record and validates its normalized events.
func piDecode(t *testing.T, p adapter.Protocol, line string) adapter.Output {
	t.Helper()
	out, err := p.Decode([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range out.Events {
		if err := event.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// startPiTurn negotiates a model change before sending mixed content.
func startPiTurn(t *testing.T) adapter.Protocol {
	t.Helper()
	run := adapter.Run{Request: service.RunRequest{Model: "one/org/model", Prompt: "hello\nworld", TrackInputAcceptance: true, Instructions: service.ProjectInstructions{Platform: "guidance"}},
		Message: adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartSkill, Name: "review"}, {Kind: adapter.PartImage, MediaType: "image/png", Data: []byte("image")}}}}
	p := pi.Adapter{}.NewProtocol(run)
	start, err := p.Start()
	if err != nil || !strings.Contains(string(start.Writes[0]), "get_state") {
		t.Fatal("missing get_state")
	}
	model := piDecode(t, p, `{"type":"response","command":"get_state","success":true,"data":{"sessionId":"s"}}`)
	if !strings.Contains(string(model.Writes[0]), `"modelId":"org/model"`) {
		t.Fatalf("selection: %s", model.Writes)
	}
	prompt := piDecode(t, p, `{"type":"response","command":"set_model","success":true}`)
	for _, part := range []string{`hello\nworld`, "guidance", "review", "image/png", "aW1hZ2U="} {
		if !strings.Contains(string(prompt.Writes[0]), part) {
			t.Fatalf("missing %q: %s", part, prompt.Writes)
		}
	}
	accepted := piDecode(t, p, `{"type":"response","command":"prompt","success":true,"data":{"disposition":"started"}}`)
	if len(accepted.Events) != 2 || accepted.Events[0].SessionID != "s" || accepted.Events[1].Content.Type != service.EventInputAccepted {
		t.Fatal(accepted)
	}
	return p
}

func TestPiStreamingAndRetry(t *testing.T) {
	p := startPiTurn(t)
	piDecode(t, p, `{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"retry","usage":{"input":10}}}`)
	if out := piDecode(t, p, `{"type":"agent_end","willRetry":true}`); out.CloseInput || len(out.Events) > 0 {
		t.Fatal("finished before retry")
	}
	if e := piDecode(t, p, `{"type":"tool_execution_start","toolCallId":"c","toolName":"read","args":{"path":"x"}}`).Events[0].Content; e.Type != service.EventToolStarted || e.ItemID != "c" {
		t.Fatal(e)
	}
	if e := piDecode(t, p, `{"type":"tool_execution_end","toolCallId":"c","result":{"content":[{"type":"text","text":"missing"}]},"isError":true}`).Events[0].Content; e.Type != service.EventToolCompleted || e.Output != "missing" || !e.IsError {
		t.Fatal(e)
	}
	if e := piDecode(t, p, `{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"done"}}`).Events[0].Content; e.Text != "done" || e.Type != service.EventAssistantTextDelta {
		t.Fatal(e)
	}
	out := piDecode(t, p, `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"text":"done"}],"usage":{"input":5,"output":2,"cacheRead":3,"totalTokens":10}}}`)
	if len(out.Events) != 1 || out.Events[0].Content.Type != service.EventUsageUpdated {
		t.Fatal("expected only a usage update")
	}
	out = piDecode(t, p, `{"type":"agent_settled","aborted":false}`)
	if e := out.Events[0]; !out.CloseInput || e.Kind != adapter.EventTurnCompleted || e.ContextTokens != 10 || e.Usage.InputTokens != 15 || e.Usage.OutputTokens != 2 || e.Usage.CacheReadTokens != 3 {
		t.Fatal(e)
	}
}

func TestPiAbortAndFailure(t *testing.T) {
	p := startPiTurn(t)
	abort, err := p.Send(adapter.Input{Kind: adapter.InputInterrupt})
	if err != nil || !strings.Contains(string(abort.Writes[0]), "abort") {
		t.Fatalf("abort: %+v %v", abort, err)
	}
	if e := piDecode(t, p, `{"type":"agent_settled","aborted":true}`).Events[0]; !e.Interrupted {
		t.Fatal(e)
	}
	p = startPiTurn(t)
	piDecode(t, p, `{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"provider failed"}}`)
	if e := piDecode(t, p, `{"type":"agent_settled"}`).Events[0]; e.Kind != adapter.EventFailed || e.Message != "provider failed" {
		t.Fatal(e)
	}
	p = pi.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{ResumeID: "expected"}})
	p.Start()
	out := piDecode(t, p, `{"type":"response","command":"get_state","success":true,"data":{"sessionId":"different"}}`)
	if len(out.Writes) != 0 || !errors.Is(out.Events[0].Err, service.ErrSessionNotFound) {
		t.Fatalf("wrong session: %+v", out)
	}
}
