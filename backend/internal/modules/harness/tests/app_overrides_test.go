package tests

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/pi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func appTurn() adapter.Run {
	return adapter.Run{Request: service.RunRequest{Prompt: "request", Overrides: &api.AgentOverrides{SystemPrompt: "replacement", Tools: []api.AgentTool{{Name: "lookup", Description: "search", Parameters: json.RawMessage(`{"type":"object"}`)}}}}, Message: adapter.TextMessage("request")}
}
func appDecode(t *testing.T, p adapter.Protocol, msg string) adapter.Output {
	t.Helper()
	out, err := p.Decode([]byte(msg))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range out.Events {
		if err := e.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}
func checkToolReply(t *testing.T, p adapter.Protocol, out adapter.Output, want string) {
	t.Helper()
	if len(out.Events) != 1 || out.Events[0].Kind != adapter.EventInteractionRequested {
		t.Fatalf("events=%+v", out.Events)
	}
	event := out.Events[0].Interaction
	if event.Method != "app/tool" || !strings.Contains(string(event.Payload), `"name":"lookup"`) {
		t.Fatal(event)
	}
	r, err := p.Send(adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: event.ID, Result: json.RawMessage(`{"output":"ok"}`)}})
	if err != nil || len(r.Writes) != 1 || !strings.Contains(string(r.Writes[0]), want) || !strings.Contains(string(r.Writes[0]), `"text":"ok"`) {
		t.Fatalf("reply=%s err=%v", r.Writes, err)
	}
}
func TestCodexAppOverrideProtocol(t *testing.T) {
	run := appTurn()
	for _, version := range []string{"0.1.0", provisioning.MustCLIVersion("CODEX_CLI_VERSION")} {
		p := codex.Adapter{}.NewProtocol(run)
		if _, err := p.Start(); err != nil {
			t.Fatal(err)
		}
		out := appDecode(t, p, `{"id":1,"result":{"userAgent":"remote-futrx/`+version+` (test)"}}`)
		if version == "0.1.0" {
			if len(out.Writes) > 0 || len(out.Events) == 0 || out.Events[0].Kind != adapter.EventFailed {
				t.Fatal("unsupported version continued")
			}
			continue
		}
		if len(out.Writes) != 2 {
			t.Fatalf("open=%s", out.Writes)
		}
		wire := string(out.Writes[1])
		for _, field := range []string{`"ephemeral":true`, `"isolatedDynamicTools":true`, `"developerInstructions":""`, `"baseInstructions":"replacement"`, `"name":"lookup"`, `"environments":[]`} {
			if !strings.Contains(wire, field) {
				t.Fatal(wire)
			}
		}
		appDecode(t, p, `{"id":2,"result":{"thread":{"id":"thread","ephemeral":true},"model":"test"}}`)
		out = appDecode(t, p, `{"id":12,"method":"item/tool/call","params":{"threadId":"thread","tool":"lookup","arguments":{"id":7}}}`)
		checkToolReply(t, p, out, `"success":true`)
	}
}

func TestClaudeAppOverrideProtocol(t *testing.T) {
	run := appTurn()
	a := claude.Adapter{}
	spec, err := a.Launch(run, adapter.LaunchContext{TempDir: "/tmp/test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"--system-prompt-file", "--safe-mode", "--tools", "", "--strict-mcp-config", "--disable-slash-commands", "--no-session-persistence"} {
		if !slices.Contains(spec.Args, arg) {
			t.Fatal(spec.Args)
		}
	}
	if len(spec.TempFiles) != 1 || string(spec.TempFiles[0].Content) != "replacement" || slices.Contains(spec.Args, "--dangerously-skip-permissions") {
		t.Fatal(spec)
	}
	p := a.NewProtocol(run)
	out, err := p.Start()
	if err != nil || out.CloseInput || len(out.Writes) != 1 || !strings.Contains(string(out.Writes[0]), "sdkMcpServers") {
		t.Fatal(out, err)
	}
	out = appDecode(t, p, `{"type":"control_response","response":{"request_id":"init","subtype":"success"}}`)
	if !strings.Contains(string(out.Writes[0]), `"content":"request"`) {
		t.Fatal(out)
	}
	out = appDecode(t, p, `{"type":"control_request","request_id":"list","request":{"subtype":"mcp_message","server_name":"app","message":{"method":"tools/list","id":0}}}`)
	if !strings.Contains(string(out.Writes[0]), `"name":"lookup"`) {
		t.Fatal(out)
	}
	out = appDecode(t, p, `{"type":"control_request","request_id":"call","request":{"subtype":"mcp_message","server_name":"app","message":{"method":"tools/call","id":1,"params":{"name":"lookup","arguments":{}}}}}`)
	checkToolReply(t, p, out, `"request_id":"call"`)
}

func TestPiAppOverrides(t *testing.T) {
	run := appTurn()
	a := pi.Adapter{}
	if _, err := a.Launch(run, adapter.LaunchContext{}); err == nil {
		t.Fatal("Pi accepted custom functions")
	}
	run.Request.Overrides.Tools = nil
	spec, err := a.Launch(run, adapter.LaunchContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.TempFiles) != 2 || string(spec.TempFiles[0].Content) != "replacement" {
		t.Fatal(spec.TempFiles)
	}
	for _, arg := range []string{"--no-tools", "--no-mcp", "--no-extensions", "--no-context-files", "--no-skills", "--system-prompt", "/prompt.md"} {
		if !slices.Contains(spec.Args, arg) {
			t.Fatal(spec.Args)
		}
	}
}
