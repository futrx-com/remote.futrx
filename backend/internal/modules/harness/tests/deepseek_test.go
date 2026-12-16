package tests

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/deepseek"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

func TestDeepSeekProjectLaunch(t *testing.T) {
	a := deepseek.Adapter{}
	m := a.Manifest()
	if m.Install.Binary != "dsh" || m.Install.PackageName != "@deepseek-ai/dsh" || m.Home.EnvVar != "DSH_HOME" || !slices.Equal(m.Scopes, []adapter.Scope{adapter.ScopeProject}) {
		t.Fatalf("manifest: %+v", m)
	}
	method := m.Auth.Methods[0]
	if method.Kind != adapter.AuthAPIKey || !method.SavedAccounts || !method.Key.Fields[0].Secret || method.Key.Fields[0].EnvVar != "DEEPSEEK_API_KEY" {
		t.Fatalf("key: %+v", method)
	}
	if err := a.ValidateKey(t.Context(), method.ID, map[string]string{"DEEPSEEK_API_KEY": "bad key"}); err == nil {
		t.Fatal("accepted malformed key")
	}
	caps, err := a.Capabilities(t.Context(), adapter.Login{Keys: map[string]string{"DEEPSEEK_API_KEY": "test-only"}})
	if err != nil || len(caps.Models) < 2 || !caps.Models[0].ProviderDefault || !slices.Equal(caps.Models[0].InputModalities, []string{"text"}) {
		t.Fatalf("capabilities: %+v %v", caps, err)
	}
	run := adapter.Run{Request: service.RunRequest{Model: "deepseek-v4-pro", ResumeID: "session-a", Prompt: "--task\ntext", Instructions: service.ProjectInstructions{Platform: "rules"}}}
	at := adapter.LaunchContext{Scope: adapter.ScopeProject, TempDir: "/tmp/turn"}
	spec, err := a.Launch(run, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(m, run); err != nil {
		t.Fatal(err)
	}
	want := []string{"--profile", "headless", "--patch", "/tmp/turn/model.yml", "--json", "--permission-mode", "workspace-write", "--approval-policy", "never", "--session-id", "session-a", "-"}
	if !slices.Equal(spec.Args, want) || len(spec.TempFiles) != 1 || !strings.Contains(string(spec.TempFiles[0].Content), "model: deepseek-v4-pro") {
		t.Fatalf("launch: %+v", spec)
	}
	out, err := a.NewProtocol(run).Start()
	if err != nil || !out.CloseInput || len(out.Writes) != 1 || string(out.Writes[0]) != "rules\n\n--task\ntext" {
		t.Fatalf("stdin: %+v %v", out, err)
	}
	run.Request.Model = "unknown\n- id: injected"
	spec, err = a.Launch(run, at)
	if err != nil || strings.Contains(string(spec.TempFiles[0].Content), "injected") {
		t.Fatalf("untrusted model in patch: %+v %v", spec, err)
	}
}

func TestDeepSeekHeadlessEvents(t *testing.T) {
	p := deepseek.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{TrackInputAcceptance: true}})
	decode := func(line string) []adapter.Event {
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
		return out.Events
	}
	if e := decode(`{"type":"session","sessionId":"s"}`)[0]; e.SessionID != "s" || e.Model != "deepseek-flash" {
		t.Fatal(e)
	}
	if events := decode(`{"type":"status","phase":"turn_start"}`); len(events) != 2 || events[1].Content.Type != service.EventInputAccepted {
		t.Fatal(events)
	}
	if e := decode(`{"type":"thinking","text":"planning"}`)[0].Content; e.Type != service.EventReasoningDelta {
		t.Fatal(e)
	}
	if e := decode(`{"type":"tool_call","callId":"c","tool":"read","input":{"path":"a"}}`)[0].Content; e.Type != service.EventToolStarted || e.ItemID != "c" || e.ToolName != "read" {
		t.Fatal(e)
	}
	if e := decode(`{"type":"tool_result","callId":"c","status":"error","result":"missing"}`)[0].Content; e.Type != service.EventToolCompleted || !e.IsError || e.Output != "missing" {
		t.Fatal(e)
	}
	decode(`{"type":"status","phase":"step_end","usage":{"inputTokens":20,"cacheReadTokens":3,"outputTokens":2}}`)
	decode(`{"type":"status","phase":"step_start"}`)
	if e := decode(`{"type":"text","text":"answer","truncated":true}`)[0].Content; e.Text != "answer" {
		t.Fatal(e)
	}
	decode(`{"type":"status","phase":"step_end","usage":{"inputTokens":10,"outputTokens":2}}`)
	if events := decode(`{"type":"status","phase":"turn_end"}`); len(events) > 0 {
		t.Fatal("premature completion")
	}
	events := decode(`{"type":"final","sessionId":"s","reason":{"kind":"completed"},"text":"answer complete"}`)
	if len(events) != 2 || events[0].Content.Text != " complete" {
		t.Fatal(events)
	}
	if e := events[1]; e.Kind != adapter.EventTurnCompleted || e.ContextTokens != 12 || e.Usage.InputTokens != 30 || e.Usage.CacheReadTokens != 3 || e.Usage.OutputTokens != 4 {
		t.Fatal(e)
	}
}

func TestDeepSeekTerminalStates(t *testing.T) {
	for _, test := range []struct {
		line string
		kind adapter.EventKind
		err  error
	}{
		{`{"type":"final","sessionId":"s","reason":{"kind":"completed"},"text":"done"}`, adapter.EventTurnCompleted, nil},
		{`{"type":"final","sessionId":"s","reason":{"kind":"error","error":{"code":"MISSING_CREDENTIAL","message":"sign in"}}}`, adapter.EventFailed, adapter.ErrNotSignedIn},
		{`{"type":"final","sessionId":"other","reason":{"kind":"completed"}}`, adapter.EventFailed, nil},
	} {
		p := deepseek.Adapter{}.NewProtocol(adapter.Run{})
		for _, line := range []string{`{"type":"session","sessionId":"s"}`, `{"type":"text","text":"done"}`} {
			if _, err := p.Decode([]byte(line)); err != nil {
				t.Fatal(err)
			}
		}
		out, err := p.Decode([]byte(test.line))
		if err != nil || len(out.Events) != 1 || out.Events[0].Kind != test.kind || !errors.Is(out.Events[0].Err, test.err) {
			t.Fatalf("%s: %+v %v", test.line, out, err)
		}
	}
}
