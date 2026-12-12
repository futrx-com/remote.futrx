package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

func TestCodexharnessRunAppServerForksAtVerifiedNativeCheckpoint(t *testing.T) {
	for _, provider := range []service.ProviderID{service.ProviderCodex} {
		t.Run(string(provider), func(t *testing.T) {
			prefix := ""
			if provider == service.ProviderCodex {
				prefix = "quoted historical tool result"
			}
			events, requests, err := codexharnessRunCheckpointServer(t, provider, prefix,
				`{"id":2,"result":{"thread":{"id":"fork-thread"},"model":"gpt-test"}}`,
				`{"id":5,"result":{"data":[{"id":"retained-turn","status":"completed"}]}}`,
			)
			if err != nil {
				t.Fatal(err)
			}
			if prefix != "" {
				if len(requests) != 6 || requests[4].Method != "thread/inject_items" || !strings.Contains(string(requests[4].Params), prefix) {
					t.Fatalf("missing history import before user turn: %#v", requests)
				}
				requests = append(requests[:4], requests[5:]...)
			}
			if len(requests) != 5 || requests[2].Method != "thread/fork" || requests[3].Method != "thread/turns/list" || requests[4].Method != "turn/start" {
				t.Fatalf("request sequence = %#v", requests)
			}
			var fork codexharnessThreadParams
			if err := json.Unmarshal(requests[2].Params, &fork); err != nil {
				t.Fatal(err)
			}
			if fork.ThreadID != "source-thread" || fork.LastTurnID != "retained-turn" || !fork.ExcludeTurns || !fork.DeferGoalContinuation {
				t.Fatalf("fork request = %#v", fork)
			}
			var verify struct {
				ThreadID      string `json:"threadId"`
				Limit         int    `json:"limit"`
				SortDirection string `json:"sortDirection"`
				ItemsView     string `json:"itemsView"`
			}
			if err := json.Unmarshal(requests[3].Params, &verify); err != nil {
				t.Fatal(err)
			}
			if verify.ThreadID != "fork-thread" || verify.Limit != 1 || verify.SortDirection != "desc" || verify.ItemsView != "notLoaded" {
				t.Fatalf("verification request = %#v", verify)
			}
			var turn codexharnessTurnParams
			if err := json.Unmarshal(requests[4].Params, &turn); err != nil {
				t.Fatal(err)
			}
			if turn.ThreadID != "fork-thread" || len(turn.Input) != 1 || turn.Input[0].Text != "new prompt" {
				t.Fatalf("new turn = %#v", turn)
			}
			if len(events) != 3 || events[0].Type != service.EventSessionUpdated || events[0].SessionID != "fork-thread" ||
				events[1].Type != service.EventInputAccepted || events[2].Type != service.EventRunCompleted || events[2].NativeCheckpoint != "new-turn" {
				t.Fatalf("events = %#v", events)
			}
			for _, event := range events {
				if event.Provider != provider {
					t.Fatalf("provider = %q, want %q", event.Provider, provider)
				}
			}
		})
	}
}

func TestCodexharnessRunAppServerRejectsUnsafeCheckpointBeforeSendingPrompt(t *testing.T) {
	for _, test := range []struct {
		name     string
		thread   string
		response string
	}{
		{name: "later turns retained", response: `{"id":5,"result":{"data":[{"id":"discarded-turn","status":"completed"}]}}`},
		{name: "missing turn", response: `{"id":5,"result":{"data":[]}}`},
		{name: "incomplete turn", response: `{"id":5,"result":{"data":[{"id":"retained-turn","status":"inProgress"}]}}`},
		{name: "interrupted turn", response: `{"id":5,"result":{"data":[{"id":"retained-turn","status":"interrupted"}]}}`},
		{name: "unknown verification method", response: `{"id":5,"error":{"code":-32601,"message":"Unknown method"}}`},
		{name: "malformed verification", response: `{"id":5,"result":{"data":"invalid"}}`},
		{name: "extra turns", response: `{"id":5,"result":{"data":[{"id":"retained-turn","status":"completed"},{"id":"discarded-turn","status":"completed"}]}}`},
		{name: "source reused", thread: `{"id":2,"result":{"thread":{"id":"source-thread"},"model":"gpt-test"}}`},
		{name: "missing native session", thread: `{"id":2,"error":{"code":-1,"message":"thread not found"}}`},
		{name: "missing native checkpoint", thread: `{"id":2,"error":{"code":-1,"message":"lastTurnId not found"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			thread := test.thread
			if thread == "" {
				thread = `{"id":2,"result":{"thread":{"id":"fork-thread"},"model":"gpt-test"}}`
			}
			events, requests, err := codexharnessRunCheckpointServer(t, service.ProviderCodex, "historical context", thread, test.response)
			if !errors.Is(err, service.ErrNativeCheckpointUnavailable) {
				t.Fatalf("error = %v, want unavailable native checkpoint", err)
			}
			for _, request := range requests {
				if request.Method == "turn/start" || request.Method == "thread/inject_items" || request.Method == "thread/resume" || request.Method == "thread/rollback" || request.Method == "thread/revert" {
					t.Fatalf("unsafe native request: %#v", request)
				}
			}
			// The run fails without naming the unverified fork as a session.
			if len(events) != 1 || events[0].Type != service.EventRunFailed {
				t.Fatalf("unverified fork emitted events: %#v", events)
			}
		})
	}
}

func TestCodexharnessRunAppServerCheckpointRequiresForkAndSource(t *testing.T) {
	for _, request := range []service.RunRequest{
		{NativeCheckpoint: "turn"},
		{NativeCheckpoint: "turn", ResumeID: "thread"},
		{NativeCheckpoint: "turn", Fork: true},
	} {
		command := exec.Command("false")
		err := codexharnessRun(t, context.Background(), command, request, "Codex", nil)
		if !errors.Is(err, service.ErrNativeCheckpointUnavailable) || command.Process != nil {
			t.Fatalf("invalid request launched provider: request=%#v, error=%v", request, err)
		}
	}
}

func TestCodexharnessAppServerOnlySuccessfulTurnsExposeNativeCheckpoint(t *testing.T) {
	for _, status := range []string{"completed", "interrupted", "failed", "unknown"} {
		t.Run(status, func(t *testing.T) {
			raw := `{"threadId":"thread","turn":{"id":"turn","status":"` + status + `"}}`
			events, _ := codexharnessNewAppServer(t).thread("thread", "gpt-test").
				turn(`{"method":"turn/completed","params":`+raw+`}`).
				run(t, service.RunRequest{Provider: service.ProviderCodex, Prompt: "work"}, "Codex", nil)
			terminal := codexharnessNativeEvents(events, "turn/completed")
			if len(terminal) != 1 {
				t.Fatalf("events = %#v", events)
			}
			want := ""
			if status == "completed" {
				want = "turn"
			}
			if terminal[0].NativeCheckpoint != want {
				t.Fatalf("checkpoint = %q, want %q", terminal[0].NativeCheckpoint, want)
			}
		})
	}
}

// codexharnessRunCheckpointServer runs a checkpoint fork of "source-thread"
// at "retained-turn", with prefix as staged history, against a shell app
// server that answers the thread request with threadResponse and the
// checkpoint check with checkpointResponse. It returns the run's events, the
// requests the server received, and the run's error.
func codexharnessRunCheckpointServer(t *testing.T, provider service.ProviderID, prefix, threadResponse, checkpointResponse string) ([]service.Event, []codexharnessWireMessage, error) {
	t.Helper()
	requestPath := filepath.Join(t.TempDir(), "requests.jsonl")
	script := `
while IFS= read -r line; do
  printf '%s\n' "$line" >> "$1"
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' "$2" ;;
    *'"id":5'*) printf '%s\n' "$3" ;;
    *'"id":8'*) printf '%s\n' '{"id":8,"result":{}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"new-turn","status":"inProgress"}}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"fork-thread","turn":{"id":"new-turn","status":"completed"}}}'
      exit 0
      ;;
  esac
done`
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var events []service.Event
	err := codexharnessRun(t, ctx, exec.Command("sh", "-c", script, "checkpoint-server", requestPath, threadResponse, checkpointResponse), service.RunRequest{
		Provider: provider, ConversationID: "chat", ResumeID: "source-thread", Fork: true,
		HistoryPrefix: prefix, NativeCheckpoint: "retained-turn", Prompt: "new prompt", TrackInputAcceptance: true,
	}, "Codex", func(event service.Event) { events = append(events, event) })
	raw, readErr := os.ReadFile(requestPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var requests []codexharnessWireMessage
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		var envelope codexharnessWireMessage
		if decodeErr := json.Unmarshal([]byte(line), &envelope); decodeErr != nil {
			t.Fatal(decodeErr)
		}
		requests = append(requests, envelope)
	}
	return events, requests, err
}

// codexharnessMaxTurnInputChars is the character limit the pinned app server
// enforces across the text of one turn/start, and so the size of each staged
// history block. TestCodexharnessStagedHistoryUsesBoundedUTF8Fields checks it
// against codexharness.HistoryInput.
const codexharnessMaxTurnInputChars = 1 << 20

// codexharnessThreadParams is the part of a thread/start, thread/resume, or
// thread/fork request the tests read.
type codexharnessThreadParams struct {
	ModelProvider         string `json:"modelProvider"`
	ApprovalPolicy        string `json:"approvalPolicy"`
	LastTurnID            string `json:"lastTurnId"`
	ExcludeTurns          bool   `json:"excludeTurns"`
	DeveloperInstructions string `json:"developerInstructions"`
	Sandbox               string `json:"sandbox"`
	ThreadID              string `json:"threadId"`
	DeferGoalContinuation bool   `json:"deferGoalContinuation"`
}

// codexharnessTurnParams is a turn/start request's params as sent on the wire.
type codexharnessTurnParams struct {
	ApprovalPolicy    string `json:"approvalPolicy"`
	CollaborationMode struct {
		Mode     service.RunMode `json:"mode"`
		Settings struct {
			DeveloperInstructions *string `json:"developer_instructions"`
			Model                 string  `json:"model"`
			ReasoningEffort       *string `json:"reasoning_effort"`
		} `json:"settings"`
	} `json:"collaborationMode"`
	Effort string `json:"effort"`
	Input  []struct {
		Text string `json:"text"`
		Type string `json:"type"`
	} `json:"input"`
	Model         string `json:"model"`
	SandboxPolicy struct {
		Type string `json:"type"`
	} `json:"sandboxPolicy"`
	ServiceTier string `json:"serviceTier"`
	ThreadID    string `json:"threadId"`
}

func TestCodexharnessStagedHistoryUsesBoundedUTF8Fields(t *testing.T) {
	// The test's limit is the one HistoryInput enforces.
	if _, _, err := codexharness.HistoryInput(conversation.History{}, strings.Repeat("x", codexharnessMaxTurnInputChars)); err != nil {
		t.Fatalf("input at the limit: %v", err)
	}
	if _, _, err := codexharness.HistoryInput(conversation.History{}, strings.Repeat("x", codexharnessMaxTurnInputChars+1)); !errors.Is(err, service.ErrPromptTransportLimit) {
		t.Fatalf("input over the limit: %v", err)
	}

	// The staged text is the preamble and the history, so the emoji is the last
	// character that fits the first block.
	preamble := utf8.RuneCountInString(service.StagedHistoryPreamble)
	history := strings.Repeat("a", codexharnessMaxTurnInputChars-1-preamble) + "🙂" + strings.Repeat("b", codexharnessMaxTurnInputChars)
	server := codexharnessNewAppServer(t).thread("fork-thread", "gpt-test").reply("thread/inject_items", `{"id":8,"result":{}}`)
	if _, err := server.run(t, service.RunRequest{Provider: service.ProviderCodex, ResumeID: "source", HistoryPrefix: history, Prompt: "continue"}, "Codex", nil); err != nil {
		t.Fatal(err)
	}
	var inject struct {
		Items []struct {
			Content []map[string]string `json:"content"`
		} `json:"items"`
	}
	if err := json.Unmarshal(server.params(t, "thread/inject_items"), &inject); err != nil || len(inject.Items) != 1 {
		t.Fatalf("inject = %#v, %v", inject, err)
	}
	blocks := inject.Items[0].Content
	var all strings.Builder
	for _, block := range blocks {
		text := block["text"]
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) > codexharnessMaxTurnInputChars || block["type"] != "input_text" {
			t.Fatal("invalid injection field")
		}
		all.WriteString(text)
	}
	if len(blocks) != 2 || all.String() != service.StagedHistoryPreamble+history {
		t.Fatal("segmented import changed retained history")
	}
}

func TestCodexharnessRemoteCompactInputFieldRejection(t *testing.T) {
	message := "Invalid response.create payload: Invalid 'input[194].content[0].text': string too long. Expected a string with maximum length 10485760, but got a string with length 14030245 instead."
	cases := []struct{ message, want string }{
		{message, "context_limit"},
		{strings.Replace(message, "input[194].content[0].text", "tool.name", 1), ""},
		{"Invalid response.create payload: unrecognized field", ""},
	}
	var notifications []string
	for _, tc := range cases {
		data, err := json.Marshal(map[string]any{"status": 400, "error": map[string]string{"type": "invalid_request_error", "message": tc.message}})
		if err != nil {
			t.Fatal(err)
		}
		notification, err := json.Marshal(map[string]any{"method": "error", "params": map[string]any{
			"error": map[string]string{"message": "Error running remote compact task: " + string(data)},
		}})
		if err != nil {
			t.Fatal(err)
		}
		notifications = append(notifications, string(notification))
	}
	events, err := codexharnessNewAppServer(t).turn(append(notifications, codexharnessTurnCompleted)...).
		run(t, service.RunRequest{Provider: service.ProviderCodex, Prompt: "compact"}, "Codex", nil)
	if err != nil {
		t.Fatal(err)
	}
	reported := codexharnessEventsOfType(events, service.EventError)
	if len(reported) != len(cases) {
		t.Fatalf("error events = %#v", reported)
	}
	for i, tc := range cases {
		if got := reported[i].Subtype; got != tc.want {
			t.Fatalf("subtype %q want %q", got, tc.want)
		}
	}
}

func TestCodexharnessGiverForkCanRecoverOnlyFromMissingThread(t *testing.T) {
	req := service.RunRequest{Provider: service.ProviderCodex, ContextOperation: service.ReadContext, ResumeID: "source", NativeCheckpoint: "checkpoint", Fork: true}
	for _, tc := range []struct {
		message string
		missing bool
	}{{"thread not found", true}, {"no rollout found for thread 123", true}, {"lastTurnId not found", false}, {"account not found", false}, {"access denied", false}} {
		failure, err := json.Marshal(map[string]any{"id": 2, "error": map[string]any{"code": -1, "message": tc.message}})
		if err != nil {
			t.Fatal(err)
		}
		server := codexharnessNewAppServer(t).reply("thread/fork", string(failure))
		codexServe(t, server)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_, err = codex.Adapter{}.ExportContext(ctx, req, adapter.Login{Machine: codexMachine(t, t.TempDir())})
		cancel()
		if errors.Is(err, service.ErrCompactionUnavailable) != tc.missing || errors.Is(err, service.ErrSessionNotFound) {
			t.Fatalf("source fork %q: %v", tc.message, err)
		}
	}
}
