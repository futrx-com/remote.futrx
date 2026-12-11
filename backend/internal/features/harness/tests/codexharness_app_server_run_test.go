package tests

import (
	"bufio"
	"bytes"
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
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestCodexharnessRunAppServerStreamsNativePlanTurn(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*)
      printf '%s\n' '{"id":1,"result":{}}'
      ;;
    *'"id":2'*)
      case "$line" in *'"approvalPolicy":"never"'*) ;; *) printf '%s\n' '{"id":2,"error":{"code":-1,"message":"missing approval policy on thread"}}'; exit 0 ;; esac
      case "$line" in *'"sandbox":"read-only"'*) ;; *) printf '%s\n' '{"id":2,"error":{"code":-1,"message":"missing sandbox policy on thread"}}'; exit 0 ;; esac
      printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-new"},"model":"gpt-test"}}'
      ;;
    *'"id":3'*)
      case "$line" in
        *'"mode":"plan"'*) ;;
        *) printf '%s\n' '{"id":3,"error":{"code":-1,"message":"missing native plan mode"}}'; exit 0 ;;
      esac
      case "$line" in *'"approvalPolicy":"never"'*) ;; *) printf '%s\n' '{"id":3,"error":{"code":-1,"message":"missing approval policy on turn"}}'; exit 0 ;; esac
      case "$line" in *'"sandboxPolicy":{"type":"readOnly"}'*) ;; *) printf '%s\n' '{"id":3,"error":{"code":-1,"message":"missing sandbox policy on turn"}}'; exit 0 ;; esac
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"item/plan/delta","params":{"threadId":"thread-new","turnId":"turn-1","itemId":"plan-1","delta":"Native plan"}}'
      printf '%s\n' '{"method":"thread/tokenUsage/updated","params":{"tokenUsage":{"last":{"inputTokens":10,"cachedInputTokens":3,"cacheWriteInputTokens":0,"outputTokens":4,"reasoningOutputTokens":2}}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-new","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      exit 0
      ;;
  esac
done`

	var events []service.Event
	err := codexharness.Run(
		context.Background(),
		exec.Command("sh", "-c", script),
		service.RunRequest{
			Provider:       service.ProviderMiniMax,
			ConversationID: "chat-1",
			Mode:           service.RunModePlan,
			Prompt:         "plan it",
			Preferences: service.RunPreferences{
				ApprovalPolicy: "never",
				SandboxPolicy:  "readOnly",
			},
		},
		"MiniMax",
		func(event service.Event) { events = append(events, event) },
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 4 {
		t.Fatalf("events = %#v", events)
	}
	for _, event := range events {
		if event.Provider != service.ProviderMiniMax {
			t.Fatalf("event provider = %q, want minimax: %#v", event.Provider, event)
		}
	}
	if events[0].Type != service.EventSessionUpdated || events[0].SessionID != "thread-new" {
		t.Fatalf("session event = %#v", events[0])
	}
	if events[1].Type != service.EventAssistantTextDelta || events[1].Text != "Native plan" {
		t.Fatalf("plan event = %#v", events[1])
	}
	if events[2].Type != service.EventUsageUpdated {
		t.Fatalf("usage event = %#v", events[2])
	}
	if events[3].Type != service.EventRunCompleted {
		t.Fatalf("completion event = %#v", events[3])
	}
	usage, ok := service.ParseUsage(events[3].Usage)
	if !ok || usage.Model != "gpt-test" || usage.InputTokens != 7 ||
		usage.CacheReadTokens != 3 || usage.OutputTokens != 4 {
		t.Fatalf("completion usage = %#v (ok=%t)", usage, ok)
	}
}

func TestCodexharnessRunAppServerKeepsChildTurnsSeparateUntilParentCompletes(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"parent-thread"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"parent-turn","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"turn/started","params":{"threadId":"child-thread","turn":{"id":"child-turn","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"item/started","params":{"threadId":"child-thread","turnId":"child-turn","item":{"id":"child-tool","type":"commandExecution","status":"inProgress","command":"inspect"}}}'
      printf '%s\n' '{"method":"item/completed","params":{"threadId":"child-thread","turnId":"child-turn","item":{"id":"child-tool","type":"commandExecution","status":"completed","command":"inspect","aggregatedOutput":"done"}}}'
      printf '%s\n' '{"method":"item/completed","params":{"threadId":"child-thread","turnId":"child-turn","item":{"id":"child-message","type":"agentMessage","text":"child report"}}}'
      printf '%s\n' '{"method":"thread/tokenUsage/updated","params":{"threadId":"child-thread","tokenUsage":{"last":{"inputTokens":100,"cachedInputTokens":10,"outputTokens":20,"reasoningOutputTokens":0}}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"child-thread","turn":{"id":"child-turn","status":"completed","items":[{"id":"child-message","type":"agentMessage","text":"child report"}]}}}'
      printf '%s\n' '{"method":"thread/status/changed","params":{"threadId":"child-thread","status":{"type":"idle"}}}'
      printf '%s\n' '{"method":"item/completed","params":{"threadId":"parent-thread","turnId":"parent-turn","item":{"id":"parent-message","type":"agentMessage","text":"parent synthesis"}}}'
      printf '%s\n' '{"method":"thread/tokenUsage/updated","params":{"threadId":"parent-thread","tokenUsage":{"last":{"inputTokens":12,"cachedInputTokens":2,"outputTokens":4,"reasoningOutputTokens":0}}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"parent-thread","turn":{"id":"parent-turn","status":"completed","items":[{"id":"parent-message","type":"agentMessage","text":"parent synthesis"}]}}}'
      exit 0
      ;;
  esac
done`

	var events []service.Event
	err := codexharness.Run(
		context.Background(),
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "delegate"},
		"Codex",
		func(event service.Event) { events = append(events, event) },
	)
	if err != nil {
		t.Fatal(err)
	}

	var assistantText strings.Builder
	var completions []service.Event
	for _, event := range events {
		if event.Type == service.EventAssistantTextDelta {
			assistantText.WriteString(event.Text)
		}
		if event.Type == service.EventRunCompleted {
			completions = append(completions, event)
		}
	}
	if assistantText.String() != "parent synthesis" {
		t.Fatalf("main assistant text = %q, want only parent synthesis", assistantText.String())
	}
	if len(completions) != 1 || completions[0].Native == nil || completions[0].Native.ThreadID != "parent-thread" {
		t.Fatalf("run completions = %#v", completions)
	}
	usage, ok := service.ParseUsage(completions[0].Usage)
	if !ok || usage.InputTokens != 10 || usage.CacheReadTokens != 2 || usage.OutputTokens != 4 {
		t.Fatalf("parent completion usage = %#v (ok=%t)", usage, ok)
	}

	collaborations := codexharnessCollaborationEvents(events)
	if len(collaborations) == 0 {
		t.Fatalf("no subagent activity emitted: %#v", events)
	}
	last := collaborations[len(collaborations)-1]
	if last.ItemID != "subagent:child-thread" || last.Status != "completed" {
		t.Fatalf("final subagent state = %#v", last)
	}
	var data map[string]any
	if err := json.Unmarshal(last.Data, &data); err != nil {
		t.Fatal(err)
	}
	states, _ := data["agentsStates"].(map[string]any)
	child, _ := states["child-thread"].(map[string]any)
	if child["message"] != "child report" || data["toolCount"] != float64(1) {
		t.Fatalf("subagent activity data = %#v", data)
	}
	tools, _ := data["tools"].([]any)
	if len(tools) != 1 {
		t.Fatalf("subagent tools = %#v", data["tools"])
	}
	tool, _ := tools[0].(map[string]any)
	input, _ := tool["input"].(map[string]any)
	startedAt, started := tool["startedAt"].(float64)
	completedAt, completed := tool["completedAt"].(float64)
	duration, timed := tool["durationMs"].(float64)
	if tool["name"] != "Bash" || tool["status"] != "completed" ||
		input["command"] != "inspect" || tool["output"] != "done" ||
		!started || !completed || !timed || completedAt < startedAt || duration < 0 {
		t.Fatalf("subagent tool detail = %#v", tool)
	}
	if events[len(events)-1].Type != service.EventRunCompleted {
		t.Fatalf("parent completion was not the final event: %#v", events)
	}
}

func TestCodexharnessRunAppServerDrainsLateCollaborationCompletion(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"item/started","params":{"threadId":"thread-1","turnId":"turn-1","item":{"id":"wait-1","type":"collabAgentToolCall","tool":"wait","status":"inProgress","receiverThreadIds":["child-1"]}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      printf '%s\n' '{"method":"item/completed","params":{"threadId":"thread-1","turnId":"turn-1","item":{"id":"wait-1","type":"collabAgentToolCall","tool":"wait","status":"completed","receiverThreadIds":["child-1"],"agentsStates":{"child-1":{"status":"completed","message":"done"}}}}}'
      exit 0
      ;;
  esac
done`

	var events []service.Event
	err := codexharness.Run(
		context.Background(),
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "wait"},
		"Codex",
		func(event service.Event) { events = append(events, event) },
	)
	if err != nil {
		t.Fatal(err)
	}

	collaborations := codexharnessCollaborationEvents(events)
	if len(collaborations) != 2 {
		t.Fatalf("collaboration events = %#v", collaborations)
	}
	if collaborations[0].Status != "inProgress" || collaborations[1].Status != "completed" {
		t.Fatalf("collaboration statuses = %q, %q", collaborations[0].Status, collaborations[1].Status)
	}
	if collaborations[1].Native == nil || collaborations[1].Native.Method != "item/completed" {
		t.Fatalf("late completion was not preserved as native: %#v", collaborations[1])
	}
	if events[len(events)-1].Type != service.EventRunCompleted {
		t.Fatalf("terminal event must follow the drained item completion: %#v", events)
	}
}

func TestCodexharnessRunAppServerResolvesUnfinishedCollaborationBeforeCompletion(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"item/started","params":{"threadId":"thread-1","turnId":"turn-1","item":{"id":"wait-1","type":"collabAgentToolCall","tool":"wait","status":"inProgress","receiverThreadIds":["child-1"]}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      exit 0
      ;;
  esac
done`

	var events []service.Event
	err := codexharness.Run(
		context.Background(),
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "wait"},
		"Codex",
		func(event service.Event) { events = append(events, event) },
	)
	if err != nil {
		t.Fatal(err)
	}

	collaborations := codexharnessCollaborationEvents(events)
	if len(collaborations) != 2 {
		t.Fatalf("collaboration events = %#v", collaborations)
	}
	resolved := collaborations[1]
	if resolved.Status != "turnEnded" || resolved.Native != nil || len(resolved.Raw) != 0 {
		t.Fatalf("synthetic collaboration resolution = %#v", resolved)
	}
	var data map[string]any
	if err := json.Unmarshal(resolved.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["remoteResolution"] != "missingItemCompletion" || data["status"] != "turnEnded" {
		t.Fatalf("synthetic resolution data = %#v", data)
	}
	if events[len(events)-1].Type != service.EventRunCompleted {
		t.Fatalf("terminal event must follow collaboration reconciliation: %#v", events)
	}
}

// codexharnessCollaborationEvents returns the collaboration events, in order.
func codexharnessCollaborationEvents(events []service.Event) []service.Event {
	var collaborations []service.Event
	for _, event := range events {
		if event.Type == service.EventCollaboration {
			collaborations = append(collaborations, event)
		}
	}
	return collaborations
}

func TestCodexharnessRunAppServerMapsMissingResumeThread(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"error":{"code":-1,"message":"thread not found"}}'; exit 0 ;;
  esac
done`

	err := codexharness.Run(
		context.Background(),
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ResumeID: "missing", Prompt: "continue"},
		"Codex",
		func(service.Event) {},
	)
	if !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("error = %v, want ErrSessionNotFound", err)
	}
}

func TestCodexharnessAppServerParserUsesRequestProvider(t *testing.T) {
	server := codexharnessNewAppServer(t).turn(`{"method":"turn/completed","params":{"turn":{"status":"completed"}}}`)
	events, err := server.run(t, service.RunRequest{Provider: service.ProviderCodex, Prompt: "work"}, "Codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	completions := codexharnessEventsOfType(events, service.EventRunCompleted)
	if len(completions) != 1 || completions[0].Provider != service.ProviderCodex {
		t.Fatalf("events = %#v", events)
	}
}

func TestCodexharnessAppServerRequestStaysPendingUntilExplicitResponse(t *testing.T) {
	server := codexharnessNewAppServer(t).
		turn(`{"id":"request-42","method":"item/fileChange/requestApproval","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1"}}`).
		reply("answer", codexharnessTurnCompleted)
	responses := make(chan service.InteractionResponse, 1)
	var answeredEarly []codexharnessWireMessage
	events, err := server.run(t, service.RunRequest{
		Provider: service.ProviderCodex, Mode: service.RunModePlan, Prompt: "work", InteractionResponses: responses,
	}, "Codex", func(event service.Event) {
		if event.Type == service.EventInteractionRequest {
			answeredEarly = codexharnessAnswers(server.requests(t))
			responses <- service.InteractionResponse{ID: `"request-42"`, Result: []byte(`{"decision":"decline"}`)}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(answeredEarly) != 0 {
		t.Fatalf("request was answered before user input: %#v", answeredEarly)
	}
	answers := codexharnessAnswers(server.requests(t))
	if len(answers) != 1 || string(answers[0].ID) != `"request-42"` || !strings.Contains(string(answers[0].Result), `"decision":"decline"`) {
		t.Fatalf("responses = %#v", answers)
	}
	requests := codexharnessEventsOfType(events, service.EventInteractionRequest)
	if len(requests) != 1 || requests[0].InteractionID != `"request-42"` {
		t.Fatalf("events = %#v", events)
	}
	done := codexharnessEventsOfType(events, service.EventInteractionDone)
	if len(done) != 1 || done[0].Status != "denied" {
		t.Fatalf("events = %#v", events)
	}
}

func TestCodexharnessAppServerDoesNotPersistSecretInteractionAnswers(t *testing.T) {
	server := codexharnessNewAppServer(t).
		turn(`{"id":9,"method":"item/tool/requestUserInput","params":{"questions":[{"id":"token","question":"Token?","isSecret":true,"options":[]}]}}`).
		reply("answer", codexharnessTurnCompleted)
	responses := make(chan service.InteractionResponse, 1)
	events, err := server.run(t, service.RunRequest{ConversationID: "chat-1", Prompt: "ask", InteractionResponses: responses}, "Codex", func(event service.Event) {
		if event.Type == service.EventInteractionRequest {
			responses <- service.InteractionResponse{ID: "9", Result: []byte(`{"answers":{"token":{"answers":["super-secret-value"]}}}`)}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(codexharnessEventsOfType(events, service.EventInteractionDone)) != 1 {
		t.Fatalf("the answer did not resolve the request: %#v", events)
	}
	persisted, err := json.Marshal(events)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(persisted), "super-secret-value") {
		t.Fatalf("secret leaked into events: %s", persisted)
	}
}

func TestCodexharnessRunAppServerUsesNativeTurnInterrupt(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      printf '%s\n' '{"method":"turn/started","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      ;;
    *'"id":4'*)
      case "$line" in
        *'"method":"turn/interrupt"'*'"threadId":"thread-1"'*'"turnId":"turn-1"'*) ;;
        *) exit 7 ;;
      esac
      printf '%s\n' '{"id":4,"result":{}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted","items":[]}}}'
      exit 0
      ;;
  esac
done`

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var events []service.Event
	err := codexharness.Run(
		ctx,
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "work"},
		"Codex",
		func(event service.Event) {
			events = append(events, event)
			if event.Type == service.EventTurnStatus && event.Status == "inProgress" {
				cancel()
			}
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 || events[len(events)-1].Type != service.EventRunInterrupted {
		t.Fatalf("events = %#v", events)
	}
}

// A run cancelled before its turn exists has nothing to interrupt. When the
// app-server never starts the turn, the run stops shortly after the cancel
// instead of waiting for the CLI to exit on its own.
func TestCodexharnessRunAppServerStopsWhenCancelledBeforeTheTurnStarts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	started := time.Now()
	err := codexharness.Run(
		ctx,
		exec.Command("sh", "-c", "exec sleep 60"),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "work"},
		"Codex",
		func(service.Event) {},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
	if elapsed := time.Since(started); elapsed > codexharness.CodexHarnessStartCancelTimeout+3*time.Second {
		t.Fatalf("Run returned after %v", elapsed)
	}
}

// A cancel during the handshake of an app-server that answers ends the run as
// soon as the handshake moves on: no turn is started, and the run does not
// wait out the start-cancel timeout.
func TestCodexharnessRunAppServerStartsNoTurnAfterACancelDuringTheHandshake(t *testing.T) {
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"method":"turn/start"'*) exit 7 ;;
    *'"id":1'*) sleep 0.3; printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
  esac
done`
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	started := time.Now()
	err := codexharness.Run(
		ctx,
		exec.Command("sh", "-c", script),
		service.RunRequest{Provider: service.ProviderCodex, ConversationID: "chat-1", Prompt: "work"},
		"Codex",
		func(service.Event) {},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancellation", err)
	}
	if elapsed := time.Since(started); elapsed >= codexharness.CodexHarnessStartCancelTimeout {
		t.Fatalf("Run waited %v for a responsive app-server", elapsed)
	}
}

func TestCodexharnessRunAppServerResumesAfterLargeResponse(t *testing.T) {
	// A server that returns turn history can send a single reply larger than
	// the old 16 MiB scanner limit. Later JSON-RPC messages must still arrive.
	script := `
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"method":"thread/resume"'*)
      printf '%s' '{"id":2,"result":{"thread":{"id":"existing","turns":[{"items":[{"text":"'
      dd if=/dev/zero bs=1048576 count=17 2>/dev/null | LC_ALL=C tr '\000' x
      printf '%s\n' '"}]}]},"model":"gpt-test"}}'
      ;;
    *'"method":"turn/start"'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"next","status":"inProgress"}}}'
      printf '%s' '{"method":"turn/completed","params":{"threadId":"existing","turn":{"id":"next","status":"completed"}}}'
      exit 0
      ;;
  esac
done`
	cmd := exec.CommandContext(t.Context(), "sh", "-c", script)
	var completed bool
	err := codexharness.Run(t.Context(), cmd, service.RunRequest{Provider: service.ProviderCodex, ResumeID: "existing", Prompt: "continue"}, "Codex", func(e service.Event) {
		if e.Type == service.EventRunCompleted && e.NativeCheckpoint == "next" {
			completed = true
		}
	})
	if err != nil || !completed {
		t.Fatalf("resumed turn completed=%t, err=%v", completed, err)
	}
}

// codexharnessAppServerArg follows "--" on the command line of a test binary
// re-run as the scripted app server of TestCodexharnessFakeAppServer.
const codexharnessAppServerArg = "codexharness-fake-app-server"

// codexharnessTurnCompleted completes the scripted app server's turn "turn-1".
// It names no thread, so it belongs to whichever thread the run opened.
const codexharnessTurnCompleted = `{"method":"turn/completed","params":{"turn":{"id":"turn-1","status":"completed"}}}`

// codexharnessAppServer scripts a fake Codex app server, played by the test
// binary re-run as TestCodexharnessFakeAppServer. After each line Remote
// sends it, the server writes the reply lines kept for that line's method, or
// for "answer" when the line is Remote's answer to a server request, and it
// logs every line it receives.
type codexharnessAppServer struct {
	dir     string
	replies map[string][]string
}

// codexharnessWireMessage is one JSON-RPC line Remote sent the app server.
type codexharnessWireMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// codexharnessNewAppServer returns a scripted app server that completes the
// handshake, opens thread "thread-1" on model "gpt-test" for any thread
// request, and completes turn "turn-1" as soon as it starts.
func codexharnessNewAppServer(t *testing.T) *codexharnessAppServer {
	t.Helper()
	server := &codexharnessAppServer{dir: t.TempDir(), replies: map[string][]string{}}
	return server.
		reply("initialize", `{"id":1,"result":{}}`).
		thread("thread-1", "gpt-test").
		turn(codexharnessTurnCompleted)
}

// reply sets the lines the server writes after it receives method, replacing
// any set before. A line that is valid JSON is compacted onto one line.
func (s *codexharnessAppServer) reply(method string, lines ...string) *codexharnessAppServer {
	compacted := make([]string, len(lines))
	for i, line := range lines {
		var buffer bytes.Buffer
		if json.Compact(&buffer, []byte(line)) == nil {
			line = buffer.String()
		}
		compacted[i] = line
	}
	s.replies[method] = compacted
	return s
}

// thread makes thread/start, thread/resume, and thread/fork open threadID on
// model.
func (s *codexharnessAppServer) thread(threadID, model string) *codexharnessAppServer {
	result, err := json.Marshal(map[string]any{"id": 2, "result": map[string]any{"thread": map[string]string{"id": threadID}, "model": model}})
	if err != nil {
		panic(err)
	}
	for _, method := range []string{"thread/start", "thread/resume", "thread/fork"} {
		s.reply(method, string(result))
	}
	return s
}

// turn makes turn/start start turn "turn-1" and then write notifications.
func (s *codexharnessAppServer) turn(notifications ...string) *codexharnessAppServer {
	return s.reply("turn/start", append([]string{`{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}`}, notifications...)...)
}

// command saves the script and returns an unstarted command that runs the
// server.
func (s *codexharnessAppServer) command(t *testing.T) *exec.Cmd {
	t.Helper()
	data, err := json.Marshal(s.replies)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "replies.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestCodexharnessFakeAppServer$", "--", codexharnessAppServerArg, s.dir)
	cmd.Env = codexharnessAppServerEnv()
	return cmd
}

// codexharnessAppServerEnv returns the environment of a test binary re-run as
// an app server: the test's own, without the race detector's one-second pause
// at exit, which every run would otherwise wait for.
func codexharnessAppServerEnv() []string {
	return append(os.Environ(), "GORACE="+strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0"))
}

// run runs req through codexharness.Run against the server, with label as
// the provider label, and returns the events it emitted and its error. observe,
// when set, sees each event as it is emitted. A run that does not end within
// ten seconds is cancelled.
func (s *codexharnessAppServer) run(t *testing.T, req service.RunRequest, label string, observe func(service.Event)) ([]service.Event, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var events []service.Event
	err := codexharness.Run(ctx, s.command(t), req, label, func(event service.Event) {
		events = append(events, event)
		if observe != nil {
			observe(event)
		}
	})
	return events, err
}

// requests returns the lines Remote has sent the server so far, in order.
func (s *codexharnessAppServer) requests(t *testing.T) []codexharnessWireMessage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.dir, "requests.jsonl"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var messages []codexharnessWireMessage
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var message codexharnessWireMessage
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			t.Fatalf("decode %q: %v", line, err)
		}
		messages = append(messages, message)
	}
	return messages
}

// params returns the params of the first request Remote sent with method,
// failing the test when there is none.
func (s *codexharnessAppServer) params(t *testing.T, method string) json.RawMessage {
	t.Helper()
	for _, message := range s.requests(t) {
		if message.Method == method {
			return message.Params
		}
	}
	t.Fatalf("no %s request in %#v", method, s.requests(t))
	return nil
}

// TestCodexharnessFakeAppServer is not a test of its own: it is the scripted
// app server of codexharnessAppServer, and it only acts when the test binary
// is re-run with codexharnessAppServerArg. It exits when its input closes.
func TestCodexharnessFakeAppServer(t *testing.T) {
	i := slices.Index(os.Args, "--")
	if i < 0 || len(os.Args) != i+3 || os.Args[i+1] != codexharnessAppServerArg {
		return
	}
	dir := os.Args[i+2]
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	data, err := os.ReadFile(filepath.Join(dir, "replies.json"))
	if err != nil {
		fail(err)
	}
	var replies map[string][]string
	if err := json.Unmarshal(data, &replies); err != nil {
		fail(err)
	}
	log, err := os.OpenFile(filepath.Join(dir, "requests.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		fail(err)
	}
	in := bufio.NewReader(os.Stdin)
	for {
		line, readErr := in.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			if _, err := log.Write(append(line, '\n')); err != nil {
				fail(err)
			}
			var message struct {
				Method string `json:"method"`
			}
			_ = json.Unmarshal(line, &message)
			key := message.Method
			if key == "" {
				key = "answer"
			}
			for _, reply := range replies[key] {
				if _, err := fmt.Fprintln(os.Stdout, reply); err != nil {
					fail(err)
				}
			}
		}
		if readErr != nil {
			os.Exit(0)
		}
	}
}

// codexharnessEventsOfType returns the events of eventType, in order.
func codexharnessEventsOfType(events []service.Event, eventType service.EventType) []service.Event {
	var matched []service.Event
	for _, event := range events {
		if event.Type == eventType {
			matched = append(matched, event)
		}
	}
	return matched
}

// codexharnessNativeEvents returns the events translated from notifications
// of method, in order.
func codexharnessNativeEvents(events []service.Event, method string) []service.Event {
	var matched []service.Event
	for _, event := range events {
		if event.Native != nil && event.Native.Method == method {
			matched = append(matched, event)
		}
	}
	return matched
}

// codexharnessAnswers returns Remote's answers to server requests among
// messages: the lines without a method.
func codexharnessAnswers(messages []codexharnessWireMessage) []codexharnessWireMessage {
	var answers []codexharnessWireMessage
	for _, message := range messages {
		if message.Method == "" {
			answers = append(answers, message)
		}
	}
	return answers
}
