package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	if strings.Join(args, " ") != "models --standalone" {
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
	assigned, err := a.Capabilities(t.Context(), adapter.Login{Machine: openCodeMachine{}, ModelProvider: "b"})
	if err != nil || len(assigned.Models) != 2 || assigned.Models[1].ID != "b/family/model" {
		t.Fatalf("assigned catalog: %+v, %v", assigned, err)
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
	out = acpFrame(t, p, `{"id":"session/set_mode","result":{}}`, "session/set_config_option")
	var set struct {
		Params struct{ SessionID, ConfigID, Value string }
	}
	if json.Unmarshal(out.Writes[0], &set) != nil || set.Params.SessionID != "s" || set.Params.ConfigID != "model" || set.Params.Value != "a/model" {
		t.Fatalf("model selection: %s", out.Writes)
	}
	out = acpFrame(t, p, `{"id":"session/set_config_option","result":{"configOptions":[{"id":"model","currentValue":"a/model"}]}}`, "session/prompt")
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

func TestOpenCodeV2LoginExport(t *testing.T) {
	a := opencode.Adapter{}
	read := func(raw string) (json.RawMessage, error) {
		return a.ReadLogin("opencode", map[string][]byte{"opencode/auth.json": []byte(raw)})
	}
	token := fmt.Sprintf(`{"integrationID":"openai","value":{"type":"oauth","methodID":"chatgpt-headless","access":%q,"refresh":"test","expires":2000000000000,"metadata":{"accountID":"iris"}}}`, nativeToken("iris", "demo"))
	key := `{"integrationID":"anthropic","value":{"type":"key","key":"demo","metadata":{"extra":true}}}`
	login, err := read("[" + token + "]")
	if err != nil || a.AccountIdentity("opencode", login)["subscription"] != "openai/iris" {
		t.Fatalf("OAuth export: %v", err)
	}
	login, err = read("[" + key + "]")
	if err != nil || a.ModelProvider(login) != "anthropic" || strings.Contains(string(login), "extra") {
		t.Fatalf("key export: %v", err)
	}
	for _, input := range []string{"[]", "[" + key + "," + token + "]", strings.Replace("["+token+"]", "iris", "other", 1), `[{"integrationID":"anthropic","value":{"type":"external"}}]`} {
		if _, err := read(input); !errors.Is(err, adapter.ErrNotSignedIn) {
			t.Fatalf("invalid export accepted: %v", err)
		}
	}
}

// OpenCode migrates the login only on first use. Later turns must pick up
// Remote's renewed access token without recreating the session database.
func TestOpenCodeSyncsAssignedLoginBeforeACP(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node unavailable")
	}
	home := t.TempDir()
	dir := filepath.Join(home, "opencode")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(dir, "opencode"), []byte("#!/bin/sh\ntest \"$1\" = acp && cat\n"), 0700); err != nil {
		t.Fatal(err)
	}
	login := filepath.Join(dir, "auth.json")
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(login, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	node := func(js string) string {
		t.Helper()
		cmd := exec.Command("node", "--no-warnings", "-e", `const db=new (require("node:sqlite").DatabaseSync)("opencode.db");`+js)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture: %v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run := func(provider string, ok bool) {
		t.Helper()
		spec, err := opencode.Adapter{}.Launch(adapter.Run{ModelProvider: provider}, adapter.LaunchContext{Home: home, AccountID: "test"})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(spec.Program, spec.Args...)
		cmd.Stdin = strings.NewReader("acp input")
		out, err := cmd.CombinedOutput()
		if (err == nil) != ok || ok && string(out) != "acp input" || !ok && strings.Contains(string(out), "secret") {
			t.Fatalf("launch: %v %q", err, out)
		}
	}
	node(`db.exec("CREATE TABLE credential (id TEXT PRIMARY KEY, integration_id TEXT, value TEXT, time_updated INTEGER)")`)
	write(`{"openai":{"type":"oauth","refresh":"","access":"new","expires":123,"accountId":"iris"}}`)
	run("openai", true) // v1 has an empty credential table before migration.
	node(`db.exec("CREATE TABLE session_v2(id TEXT)");
	db.prepare("INSERT INTO credential VALUES ('one','openai',?,0)").run(JSON.stringify({type:"oauth",refresh:"",access:"old",metadata:{accountID:"iris"}}))`)
	run("openai", true)
	run("openai", true)
	write(`{"openai":{"type":"oauth","access":"secret","accountId":"other"}}`)
	run("openai", false)
	write(`{"openai":{"type":"oauth","access":"secret","refresh":"secret","accountId":"iris"}}`)
	run("openai", false)
	write("secret invalid JSON")
	run("openai", false)
	if got := node(`const v=JSON.parse(db.prepare("SELECT value FROM credential WHERE id='one'").get().value);console.log([v.access,v.expires,v.refresh,v.metadata.accountID].join("/"))`); got != "new/123//iris" {
		t.Fatalf("unexpected credential: %s", got)
	}
}
