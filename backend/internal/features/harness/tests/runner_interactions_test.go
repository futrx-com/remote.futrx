package tests

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// runnerAskAdapter is a bridged harness whose CLI keeps its input open and
// asks for approvals. It prints JSON lines: {"ask":<id>} asks to approve a
// command, {"text"} is text, {"done"} completes the turn, and
// {"interrupted"} ends it interrupted. Remote answers with an
// {"answer":<id>,"result":...} line and interrupts with "interrupt".
type runnerAskAdapter struct {
	runnerBridgeAdapter
}

// runnerAskProtocol is runnerAskAdapter's per-process state.
type runnerAskProtocol struct {
	prompt string
}

// runnerAskLine is one line of runnerAskAdapter's CLI.
type runnerAskLine struct {
	Ask         string `json:"ask"`
	Text        string `json:"text"`
	Done        bool   `json:"done"`
	Interrupted bool   `json:"interrupted"`
}

// runnerAskMethod is the native name of runnerAskAdapter's approvals.
const runnerAskMethod = "item/commandExecution/requestApproval"

// Manifest claims interactions.
func (runnerAskAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Features.Turns.Interactions = true
	return manifest
}

// NewProtocol returns the protocol state of one process.
func (runnerAskAdapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &runnerAskProtocol{prompt: run.Message.Text()}
}

// Start writes the prompt and keeps the input open.
func (p *runnerAskProtocol) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(p.prompt + "\n")}}, nil
}

// Decode turns one JSON line into events.
func (p *runnerAskProtocol) Decode(data []byte) (adapter.Output, error) {
	var line runnerAskLine
	if err := json.Unmarshal(data, &line); err != nil {
		return adapter.Output{}, err
	}
	var event adapter.Event
	switch {
	case line.Ask != "":
		event = adapter.Event{Kind: adapter.EventInteractionRequested, Interaction: &adapter.Interaction{
			ID: line.Ask, Method: runnerAskMethod, Payload: json.RawMessage(`{"command":"ls"}`), Kind: adapter.InteractionApproval,
		}}
	case line.Text != "":
		event = adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: line.Text}}
	case line.Done:
		event = adapter.Event{Kind: adapter.EventTurnCompleted}
	case line.Interrupted:
		event = adapter.Event{Kind: adapter.EventTurnCompleted, Interrupted: true}
	default:
		return adapter.Output{}, nil
	}
	return adapter.Output{Events: []adapter.Event{event}}, nil
}

// Send writes an answer, closing its request, and an interrupt.
func (p *runnerAskProtocol) Send(input adapter.Input) (adapter.Output, error) {
	switch input.Kind {
	case adapter.InputAnswer:
		line, err := json.Marshal(map[string]any{"answer": input.Answer.ID, "result": input.Answer.Result})
		if err != nil {
			return adapter.Output{}, err
		}
		return adapter.Output{
			Writes: [][]byte{append(line, '\n')},
			Events: []adapter.Event{{Kind: adapter.EventInteractionResolved, Interaction: &adapter.Interaction{
				ID: input.Answer.ID, Method: runnerAskMethod, Status: "approved", Answers: input.Answer.Result,
			}}},
		}, nil
	case adapter.InputInterrupt:
		return adapter.Output{Writes: [][]byte{[]byte("interrupt\n")}}, nil
	}
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// TestRunnerSessionAnswersAnInteraction checks that an answer the protocol
// sends together with the resolution of its request is accepted: the
// request no longer waits once the answer is on its way.
func TestRunnerSessionAnswersAnInteraction(t *testing.T) {
	record := runnerNewRecorder()
	script := `read prompt; echo '{"ask":"r1"}'; read answer; echo '{"text":"answered"}'; echo '{"done":true}'`
	session, err := runner.Start(context.Background(), exec.Command("sh", "-c", script), runnerAskAdapter{}, adapter.Run{Message: adapter.TextMessage("hi")}, record.record)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !runnerRecorded(record, adapter.EventInteractionRequested) {
		if time.Now().After(deadline) {
			session.Stop()
			t.Fatal("the CLI never asked")
		}
		time.Sleep(10 * time.Millisecond)
	}
	answer := service.InteractionResponse{ID: "r1", Result: json.RawMessage(`{"decision":"accept"}`)}
	if err := session.Send(adapter.Input{Kind: adapter.InputAnswer, Answer: answer}); err != nil {
		t.Fatalf("Send(answer) = %v", err)
	}
	if outcome, err := session.Wait(); err != nil || outcome.Result != adapter.ResultCompleted {
		t.Fatalf("Wait() = %+v, %v", outcome, err)
	}
}

// runnerRecorded reports whether record holds an event of kind.
func runnerRecorded(record *runnerRecorder, kind adapter.EventKind) bool {
	record.mu.Lock()
	defer record.mu.Unlock()
	for _, update := range record.updates {
		if update.Event.Kind == kind {
			return true
		}
	}
	return false
}

// TestRunnerBridgedRunAsksAndTakesAnswers checks interactions through the
// bridged provider: the request reaches the chat as a card with its method,
// input, and kind; the user's answer reaches the CLI; and the card closes
// with how it was answered.
func TestRunnerBridgedRunAsksAndTakesAnswers(t *testing.T) {
	record := t.TempDir()
	runnerInstallFakeCLI(t, `read prompt; echo '{"ask":"r1"}'; read answer; printf '%s' "$answer" > '`+record+`/answer'; echo '{"text":"answered"}'; echo '{"done":true}'`)
	provider, _ := runnerBridgedProvider(t, runnerAskAdapter{}, true)
	answers := make(chan service.InteractionResponse, 1)
	ctx, cancel := context.WithTimeout(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")), 10*time.Second)
	defer cancel()
	var events []service.Event
	err := provider.Run(ctx, service.RunRequest{
		Provider: "acme", ConversationID: "chat", Cwd: t.TempDir(), Prompt: "hello", InteractionResponses: answers,
	}, func(event service.Event) {
		events = append(events, event)
		if event.Type == service.EventInteractionRequest {
			answers <- service.InteractionResponse{ID: event.InteractionID, Result: json.RawMessage(`{"decision":"accept"}`)}
		}
	})
	if err != nil || ctx.Err() != nil {
		t.Fatalf("Run() = %v (%v)", err, ctx.Err())
	}
	request := runnerFirstEvent(events, service.EventInteractionRequest)
	if request == nil || request.InteractionID != "r1" || request.ToolName != runnerAskMethod ||
		string(request.Input) != `{"command":"ls"}` || request.Status != "approval" {
		t.Fatalf("interaction request = %+v", request)
	}
	done := runnerFirstEvent(events, service.EventInteractionDone)
	if done == nil || done.InteractionID != "r1" || done.ToolName != runnerAskMethod || done.Status != "approved" ||
		string(done.Data) != `{"decision":"accept"}` {
		t.Fatalf("interaction done = %+v", done)
	}
	if sent, _ := os.ReadFile(filepath.Join(record, "answer")); string(sent) != `{"answer":"r1","result":{"decision":"accept"}}` {
		t.Fatalf("the CLI got %q", sent)
	}
	if last := events[len(events)-1]; last.Type != service.EventRunCompleted {
		t.Fatalf("last event = %+v", last)
	}
}

// runnerFirstEvent returns the first event of eventType, or nil.
func runnerFirstEvent(events []service.Event, eventType service.EventType) *service.Event {
	for i := range events {
		if events[i].Type == eventType {
			return &events[i]
		}
	}
	return nil
}

// TestRunnerStoppedRunInterruptsTheTurn checks that stopping a run whose
// CLI takes interrupts sends one and lets the CLI end its turn, rather
// than killing it.
func TestRunnerStoppedRunInterruptsTheTurn(t *testing.T) {
	record := t.TempDir()
	runnerInstallFakeCLI(t, `read prompt; echo '{"text":"working"}'; read command; printf '%s' "$command" > '`+record+`/command'; echo '{"interrupted":true}'`)
	provider, _ := runnerBridgedProvider(t, runnerAskAdapter{}, true)
	ctx, cancel := context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")))
	defer cancel()
	started := time.Now()
	var events []service.Event
	err := provider.Run(ctx, service.RunRequest{Provider: "acme", ConversationID: "chat", Cwd: t.TempDir(), Prompt: "hello"}, func(event service.Event) {
		events = append(events, event)
		if event.Type == service.EventAssistantTextDelta && strings.Contains(event.Text, "working") {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if command, _ := os.ReadFile(filepath.Join(record, "command")); string(command) != "interrupt" {
		t.Fatalf("the CLI got %q, want an interrupt", command)
	}
	if last := events[len(events)-1]; last.Type != service.EventRunInterrupted {
		t.Fatalf("last event = %+v, want the interrupted turn", last)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the stopped run took %v: the CLI was killed after the grace, not interrupted", elapsed)
	}
}

// TestRunnerStoppedRunThatDiesReportsNothing checks that a stopped run whose
// CLI took the interrupt but died without ending its turn is not reported
// as a turn the CLI interrupted.
func TestRunnerStoppedRunThatDiesReportsNothing(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo '{"text":"working"}'; read command; exit 3`)
	provider, _ := runnerBridgedProvider(t, runnerAskAdapter{}, true)
	ctx, cancel := context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")))
	defer cancel()
	var events []service.Event
	err := provider.Run(ctx, service.RunRequest{Provider: "acme", ConversationID: "chat", Cwd: t.TempDir(), Prompt: "hello"}, func(event service.Event) {
		events = append(events, event)
		if event.Type == service.EventAssistantTextDelta {
			cancel()
		}
	})
	if err != nil || runnerFirstEvent(events, service.EventRunInterrupted) != nil {
		t.Fatalf("Run() = %v, events %+v", err, events)
	}
}

// TestRunnerSessionStopsALingeringCLI checks that a CLI that does not exit
// once its run settled and its input closed is stopped after the grace, and
// the run still completes.
func TestRunnerSessionStopsALingeringCLI(t *testing.T) {
	record := runnerNewRecorder()
	script := `read prompt; echo '{"done":true}'; exec sleep 60`
	session, err := runner.Start(context.Background(), exec.Command("sh", "-c", script), runnerAskAdapter{},
		adapter.Run{Message: adapter.TextMessage("hi")}, record.record, runner.WithExitGrace(200*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _, _ = session.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		session.Stop()
		t.Fatal("the lingering CLI was not stopped")
	}
	if outcome, err := session.Wait(); err != nil || outcome.Result != adapter.ResultCompleted {
		t.Fatalf("Wait() = %+v, %v; want the completed run", outcome, err)
	}
}
