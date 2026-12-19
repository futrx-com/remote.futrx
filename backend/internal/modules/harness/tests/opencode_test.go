package tests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/opencode"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// openCodeMachine supplies the CLI's work directory and model listing.
type openCodeMachine struct{ adapter.Machine }

// WorkDir reports the path as seen by the CLI.
func (openCodeMachine) WorkDir() string { return "/workspace" }

// Output returns a duplicate, a diagnostic and two valid model IDs.
func (openCodeMachine) Output(_ context.Context, args ...string) ([]byte, error) {
	if strings.Join(args, " ") != "models" {
		return nil, errors.New("unexpected command")
	}
	return []byte("a/model\nwarning: stale/cache\na/model\nb/family/model\n"), nil
}

func TestOpenCodeCatalog(t *testing.T) {
	a := opencode.Adapter{}
	if !slices.Contains(a.Manifest().Auth.Methods[0].Credentials.Env, "OPENCODE_DISABLE_AUTOUPDATE=1") {
		t.Fatal("OpenCode discovery and runs must disable self-updates")
	}
	live, err := a.Capabilities(t.Context(), adapter.Login{Machine: openCodeMachine{}})
	if err != nil || live.Source != service.CapabilitySourceLive || len(live.Models) != 3 || live.Models[0].ID != "" || live.Models[2].ID != "b/family/model" {
		t.Fatalf("catalog: %+v, %v", live, err)
	}
	fallback, err := a.Capabilities(t.Context(), adapter.Login{})
	if err != nil || fallback.Warning == "" || len(fallback.Models) != 1 || fallback.Source != service.CapabilitySourceFallback {
		t.Fatalf("fallback: %+v, %v", fallback, err)
	}
}

// acpFrame feeds a CLI response and checks any outbound JSON-RPC method.
func acpFrame(t *testing.T, p adapter.Protocol, line, want string) adapter.Output {
	t.Helper()
	var out adapter.Output
	var err error
	if line == "" {
		out, err = p.Start()
	} else {
		out, err = p.Decode([]byte(line))
	}
	if err != nil {
		t.Fatal(err)
	}
	if want != "" {
		var frame struct{ Method string }
		if len(out.Writes) != 1 || json.Unmarshal(out.Writes[0], &frame) != nil || frame.Method != want {
			t.Fatalf("want %s, got %s", want, out.Writes)
		}
	} else if len(out.Writes) > 0 {
		t.Fatalf("unexpected writes: %s", out.Writes)
	}
	return out
}

// openCodePrompt negotiates a new session or resumes without replay.
func openCodePrompt(t *testing.T, resume string) adapter.Protocol {
	t.Helper()
	a := opencode.Adapter{}
	run := adapter.Run{Request: service.RunRequest{ResumeID: resume, Mode: service.RunModePlan, Model: "a/model", Prompt: "hello\nworld", Instructions: service.ProjectInstructions{Platform: "platform guidance"}},
		Message: adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartSkill, Name: "review"}, {Kind: adapter.PartText, Text: "hello\nworld"}}}}
	prepared, err := a.Prepare(t.Context(), run, adapter.Login{Machine: openCodeMachine{}})
	if err != nil {
		t.Fatal(err)
	}
	p := a.NewProtocol(prepared.Run)
	acpFrame(t, p, "", "initialize")
	method := "session/new"
	response := `{"id":"session/new","result":{"sessionId":"s"}}`
	if resume != "" {
		method = "session/resume"
		response = `{"id":"session/resume","result":{}}`
	}
	out := acpFrame(t, p, `{"id":"initialize","result":{"protocolVersion":1}}`, method)
	if !strings.Contains(string(out.Writes[0]), "/workspace") || resume != "" && !strings.Contains(string(out.Writes[0]), `"sessionId":"s"`) {
		t.Fatalf("session: %s", out.Writes)
	}
	out = acpFrame(t, p, response, "session/set_mode")
	if !strings.Contains(string(out.Writes[0]), `"modeId":"plan"`) {
		t.Fatalf("mode: %s", out.Writes)
	}
	acpFrame(t, p, `{"id":"session/set_mode","result":{}}`, "session/set_model")
	out = acpFrame(t, p, `{"id":"session/set_model","result":{}}`, "session/prompt")
	if len(out.Events) != 1 || out.Events[0].SessionID != "s" || out.Events[0].Model != "a/model" {
		t.Fatalf("session event: %+v", out.Events)
	}
	for _, part := range []string{"platform guidance", "review", `hello\nworld`} {
		if !strings.Contains(string(out.Writes[0]), part) {
			t.Fatalf("missing %q: %s", part, out.Writes)
		}
	}
	return p
}

func TestOpenCodeStream(t *testing.T) {
	p := openCodePrompt(t, "")
	update := func(id, body string) []adapter.Event {
		return acpFrame(t, p, `{"method":"session/update","params":{"sessionId":"`+id+`","update":`+body+`}}`, "").Events
	}
	chunk := `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ok"}}`
	if len(update("other", chunk)) != 0 {
		t.Fatal("unrelated session reached chat")
	}
	if e := update("s", chunk)[0].Content; e.Text != "ok" || e.Type != service.EventAssistantTextDelta {
		t.Fatalf("text: %+v", e)
	}
	if e := update("s", `{"sessionUpdate":"tool_call","title":"bash","toolCallId":"t"}`)[0].Content; e.Type != service.EventToolStarted || e.ToolName != "bash" {
		t.Fatalf("tool: %+v", e)
	}
	if e := update("s", `{"sessionUpdate":"tool_call_update","toolCallId":"t","status":"failed","content":[{"content":{"text":"rejected"}}]}`)[0].Content; e.Type != service.EventToolCompleted || e.ItemID != "t" || !e.IsError || e.Output != "rejected" {
		t.Fatalf("tool result: %+v", e)
	}
	update("s", `{"sessionUpdate":"usage_update","used":31}`)
	out := acpFrame(t, p, `{"id":"session/prompt","result":{"stopReason":"end_turn","usage":{"inputTokens":30,"outputTokens":1}}}`, "")
	if e := out.Events[0]; !out.CloseInput || e.Kind != adapter.EventTurnCompleted || e.Usage.InputTokens != 30 || e.Usage.OutputTokens != 1 || e.ContextTokens != 31 {
		t.Fatalf("completion: %+v", e)
	}
}

func TestOpenCodePermissionsAndCancel(t *testing.T) {
	p := openCodePrompt(t, "s")
	for decision, want := range map[string]string{"accept": "yes", "acceptForSession": "yes", "decline": "no", "unexpected": "cancelled"} {
		out := acpFrame(t, p, `{"method":"session/request_permission","id":0,"params":{"sessionId":"s","toolCall":{"title":"ls"},"options":[{"optionId":"yes","kind":"allow_once"},{"optionId":"all","kind":"allow_always"},{"optionId":"no","kind":"reject_once"}]}}`, "")
		ask := out.Events[0].Interaction
		answer := adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: ask.ID, Result: json.RawMessage(`{"decision":"` + decision + `"}`)}}
		reply, err := p.Send(answer)
		if err != nil || len(reply.Writes) != 1 || !strings.Contains(string(reply.Writes[0]), `"id":0`) || !strings.Contains(string(reply.Writes[0]), `"`+want+`"`) || reply.Events[0].Kind != adapter.EventInteractionResolved {
			t.Fatalf("%s: %s %v", decision, reply.Writes, err)
		}
		if _, err := p.Send(answer); !errors.Is(err, adapter.ErrInputUnsupported) {
			t.Fatal("accepted a stale answer")
		}
	}
	cancel, err := p.Send(adapter.Input{Kind: adapter.InputInterrupt})
	if err != nil || !strings.Contains(string(cancel.Writes[0]), "session/cancel") {
		t.Fatalf("cancel: %s %v", cancel.Writes, err)
	}
	if out := acpFrame(t, p, `{"id":"session/prompt","result":{"stopReason":"cancelled"}}`, ""); !out.CloseInput || !out.Events[0].Interrupted {
		t.Fatalf("interrupt: %+v", out)
	}
}

func TestOpenCodeSetupFailure(t *testing.T) {
	p := opencode.Adapter{}.NewProtocol(adapter.Run{})
	acpFrame(t, p, "", "initialize")
	acpFrame(t, p, `{"id":"initialize","result":{}}`, "session/new")
	out := acpFrame(t, p, `{"id":"session/new","error":{"code":-32000,"message":"Authentication required"}}`, "")
	if !out.CloseInput || out.Events[0].Kind != adapter.EventFailed || !errors.Is(out.Events[0].Err, adapter.ErrNotSignedIn) {
		t.Fatalf("failure: %+v", out)
	}
}
