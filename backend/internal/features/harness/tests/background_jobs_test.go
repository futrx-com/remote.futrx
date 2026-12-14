package tests

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

func TestClaudeBackgroundCommandSurvivesExitGrace(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	script := `cat >/dev/null
echo '{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"a","task_type":"local_bash","description":"testing"}]}'
echo '{"type":"result","is_error":false,"result":"reply"}'
sleep 0.3
echo '{"type":"system","subtype":"task_notification","task_id":"a","status":"completed","summary":"passed"}'
echo '{"type":"system","subtype":"background_tasks_changed","tasks":[]}'
echo '{"type":"system","subtype":"status","status":"requesting"}'
echo '{"type":"result","is_error":false,"result":"follow-up"}'`
	var done bool
	s, err := runner.Start(ctx, exec.Command("sh", "-c", script), claude.Adapter{}, adapter.Run{Request: service.RunRequest{Prompt: "test"}}, func(u runner.Update) {
		if u.Event.Kind == adapter.EventJobFinished && u.Event.Content.Status == "completed" {
			done = true
		}
	}, runner.WithExitGrace(100*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.Wait()
	if err != nil || !done || o.Turns != 2 || len(o.AbandonedJobs) > 0 {
		t.Fatalf("%+v %v, done %t", o, err, done)
	}
}

func TestClaudeBackgroundSnapshot(t *testing.T) {
	d := claudeNewDecoder(t, service.RunRequest{})
	snapshot := `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"a","run_id":"2","task_type":"local_agent"},{"task_id":"b","ambient":true}]}`
	events := d.decode(snapshot)
	if len(events) != 2 || events[0].Kind != adapter.EventJobStarted || !strings.Contains(string(events[0].Content.Data), "subagent") {
		t.Fatal(events)
	}
	if len(d.decode(snapshot)) != 1 {
		t.Fatal("duplicate snapshot")
	}
	if len(d.decode(`{"type":"system","subtype":"task_notification","task_id":"a","run_id":"1","status":"completed"}`)) != 1 {
		t.Fatal("stale notification closed a resumed task")
	}
	events = d.decode(`{"type":"system","subtype":"background_tasks_changed","tasks":[]}`)
	if events[0].Kind != adapter.EventJobFinished || events[0].Content.Status != "unknown" {
		t.Fatal(events)
	}
}

func TestCodexBackgroundCommandAfterReply(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	script := `
read -r line
echo '{"id":1,"result":{}}'
read -r line
read -r line
echo '{"id":2,"result":{"thread":{"id":"root"},"model":"gpt-test"}}'
read -r line
echo '{"id":3,"result":{"turn":{"id":"t","status":"inProgress"}}}'
echo '{"method":"item/started","params":{"threadId":"root","item":{"id":"c","processId":"7","type":"commandExecution","command":"test"}}}'
echo '{"method":"turn/completed","params":{"threadId":"root","turn":{"id":"t","status":"completed"}}}'
read -r line || exit 2
case "$line" in *backgroundTerminals/list*) ;; *) exit 3;; esac
echo '{"id":10,"result":{"data":[{"itemId":"c","processId":"7"}]}}'
sleep 0.1
echo '{"method":"item/commandExecution/outputDelta","params":{"itemId":"c","delta":"passed"}}'
echo '{"method":"item/completed","params":{"threadId":"root","item":{"id":"c","type":"commandExecution","exitCode":0,"status":"completed"}}}'
cat >/dev/null`
	var got []string
	err := codexharnessRun(t, ctx, exec.Command("sh", "-c", script), service.RunRequest{Prompt: "test"}, "Codex", func(e service.Event) {
		if e.Subtype == "background_task" {
			got = append(got, e.Status)
			if e.Status == "completed" && !strings.Contains(string(e.Data), "passed") {
				t.Error("missing output")
			}
		} else if e.Type == service.EventRunCompleted {
			got = append(got, "end")
		}
	})
	if err != nil || strings.Join(got, ",") != "running,completed,end" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestCodexBackgroundTerminalReconciliation(t *testing.T) {
	p := codex.NewProtocol(adapter.Run{Message: adapter.TextMessage("test")}, "Codex")
	decode := func(line string) adapter.Output {
		o, err := p.Decode([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	decode(`{"method":"item/started","params":{"threadId":"root","item":{"id":"c","processId":"7","type":"commandExecution"}}}`)
	o := decode(`{"method":"turn/completed","params":{"threadId":"root","turn":{"id":"t","status":"completed"}}}`)
	if o.CloseInput || len(o.Writes) != 1 {
		t.Fatal(o)
	}
	var req struct{ ID int }
	if err := json.Unmarshal(o.Writes[0], &req); err != nil {
		t.Fatal(err)
	}
	empty, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]any{"data": []any{}}})
	if len(decode(string(empty)).Events) > 0 {
		t.Fatal("premature completion")
	}
	p.(adapter.JobPoller).PollJobs()
	o = decode(string(empty))
	if len(o.Events) != 1 || o.Events[0].Content.Status != "unknown" {
		t.Fatal(o)
	}
}

func TestKimiBackgroundReceipt(t *testing.T) {
	p := kimi.Adapter{}.NewProtocol(adapter.Run{})
	_, err := p.Decode([]byte(`{"role":"assistant","tool_calls":[{"id":"a","function":{"name":"Agent","arguments":"{}"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	o, err := p.Decode([]byte(`{"role":"tool","tool_call_id":"a","content":"task_id: x\nstatus: running\nagent_id: a\nautomatic_notification: true"}`))
	if err != nil || o.Events[0].Kind != adapter.EventJobStarted {
		t.Fatal(o, err)
	}
	o, err = p.Decode([]byte(`{"role":"meta","type":"session.resume_hint"}`))
	if err != nil || o.Events[0].Kind != adapter.EventJobFinished || o.Events[0].Content.Status != "unknown" {
		t.Fatal(o, err)
	}
}

func TestCodexChildFinishesAfterParent(t *testing.T) {
	p := codex.NewProtocol(adapter.Run{Message: adapter.TextMessage("test")}, "Codex")
	l := adapter.NewLifecycle(adapter.TurnFeatures{BackgroundJobs: true})
	if err := l.Sent(adapter.Input{Kind: adapter.InputTurn}); err != nil {
		t.Fatal(err)
	}
	decode := func(line string) adapter.Output {
		t.Helper()
		o, err := p.Decode([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range o.Events {
			if _, err := l.Observe(event); err != nil {
				t.Fatal(err)
			}
		}
		return o
	}
	decode(`{"method":"turn/started","params":{"threadId":"parent","turn":{"id":"a","status":"inProgress"}}}`)
	decode(`{"method":"turn/started","params":{"threadId":"child","turn":{"id":"b","status":"inProgress"}}}`)
	parent := decode(`{"method":"turn/completed","params":{"threadId":"parent","turn":{"id":"a","status":"completed"}}}`)
	if parent.CloseInput || l.State() != adapter.StateBackground {
		t.Fatalf("early shutdown %+v %v", parent, l.State())
	}
	child := decode(`{"method":"turn/completed","params":{"threadId":"child","turn":{"id":"b","status":"completed","items":[{"type":"agentMessage","text":"late review"}]}}}`)
	if !l.Settled() || len(child.Events) != 2 || !strings.Contains(string(child.Events[0].Content.Data), "late review") {
		t.Fatalf("child %+v %v", child, l.State())
	}
	if o := l.Exited(nil); o.Turns != 1 || o.Result != adapter.ResultCompleted {
		t.Fatal(o)
	}
}

func TestClaudeSubagentToolIdentity(t *testing.T) {
	d := claudeNewDecoder(t, service.RunRequest{})
	starts := claudeContents(d.decode(`{"type":"assistant","parent_tool_use_id":"agent","message":{"content":[{"type":"tool_use","id":"bash","name":"Bash","input":{"command":"pwd"}}]}}`))
	if len(starts) != 1 || starts[0].ParentToolUseID != "agent" || string(starts[0].Input) != `{"command":"pwd"}` {
		t.Fatal(starts)
	}
	ends := claudeContents(d.decode(`{"type":"user","tool_use_result":{"agentId":"worker"},"message":{"content":[{"type":"tool_result","tool_use_id":"agent","content":"launched"}]}}`))
	if len(ends) != 1 || ends[0].AgentID != "worker" {
		t.Fatal(ends)
	}
	started := `{"type":"system","subtype":"task_started","task_id":"worker","tool_use_id":"agent"}`
	if len(d.decode(started)) != 1 {
		t.Fatal("foreground tool registered as background job")
	}
	snapshot := `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"worker","task_type":"local_agent"}]}`
	d.decode(snapshot)
	events := d.decode(started)
	if len(events) != 2 || !strings.Contains(string(events[0].Content.Data), `"toolUseId":"agent"`) {
		t.Fatal(events)
	}
	if len(d.decode(snapshot)) != 1 {
		t.Fatal("snapshot lost the tool ID")
	}
	events = d.decode(`{"type":"system","subtype":"task_notification","task_id":"worker","status":"completed"}`)
	if !strings.Contains(string(events[0].Content.Data), `"toolUseId":"agent"`) {
		t.Fatal(events)
	}
}
