package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// codexharnessRespondToRequest runs a turn in which the app server sends a
// method request with params, answers it with result, and returns the
// interaction-done event the answer produced.
func codexharnessRespondToRequest(t *testing.T, method, params, result string) service.Event {
	t.Helper()
	server := codexharnessNewAppServer(t).
		turn(`{"id":7,"method":"`+method+`","params":`+params+`}`).
		reply("answer", codexharnessTurnCompleted)
	responses := make(chan service.InteractionResponse, 1)
	events, err := server.run(t, service.RunRequest{ConversationID: "chat-1", Prompt: "ask", InteractionResponses: responses}, "Codex", func(event service.Event) {
		if event.Type == service.EventInteractionRequest {
			responses <- service.InteractionResponse{ID: "7", Result: []byte(result)}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	requests := codexharnessEventsOfType(events, service.EventInteractionRequest)
	done := codexharnessEventsOfType(events, service.EventInteractionDone)
	if len(requests) != 1 || len(done) != 1 {
		t.Fatalf("events = %#v", events)
	}
	return done[0]
}

func TestCodexharnessAppServerRecordsAnswersOnTheResolvedEvent(t *testing.T) {
	resolved := codexharnessRespondToRequest(t,
		"item/tool/requestUserInput",
		`{"questions":[
			{"id":"env","question":"Which environment?","options":[{"label":"staging"},{"label":"production"}]},
			{"question":"Anything else?","options":[]}
		]}`,
		`{"answers":{"env":{"answers":["staging"]},"1":{"answers":["ship it"]}}}`,
	)

	var data struct {
		Answers map[string][]string `json:"answers"`
	}
	if err := json.Unmarshal(resolved.Data, &data); err != nil {
		t.Fatalf("resolved data = %s: %v", resolved.Data, err)
	}
	if got := data.Answers["env"]; len(got) != 1 || got[0] != "staging" {
		t.Fatalf("env answers = %q, want [staging]", got)
	}
	// A question without an id is keyed by its index, as the browser keys it.
	if got := data.Answers["1"]; len(got) != 1 || got[0] != "ship it" {
		t.Fatalf("index-keyed answers = %q, want [ship it]", got)
	}
}

func TestCodexharnessAppServerRecordsOnlyTheNonSecretAnswers(t *testing.T) {
	resolved := codexharnessRespondToRequest(t,
		"item/tool/requestUserInput",
		`{"questions":[
			{"id":"token","question":"Token?","isSecret":true,"options":[]},
			{"id":"region","question":"Region?","options":[]}
		]}`,
		`{"answers":{"token":{"answers":["super-secret-value"]},"region":{"answers":["eu-west-1"]}}}`,
	)

	if strings.Contains(string(resolved.Data), "super-secret-value") || strings.Contains(string(resolved.Data), `"token"`) {
		t.Fatalf("secret answer recorded: %s", resolved.Data)
	}
	if !strings.Contains(string(resolved.Data), "eu-west-1") {
		t.Fatalf("resolved data = %s, want the non-secret answer", resolved.Data)
	}
}

func TestCodexharnessAppServerRecordsNothingForAnAllSecretPromptOrAnApproval(t *testing.T) {
	secret := codexharnessRespondToRequest(t,
		"item/tool/requestUserInput",
		`{"questions":[{"id":"token","question":"Token?","isSecret":true,"options":[]}]}`,
		`{"answers":{"token":{"answers":["super-secret-value"]}}}`,
	)
	if len(secret.Data) != 0 {
		t.Fatalf("all-secret prompt data = %s, want none", secret.Data)
	}

	approval := codexharnessRespondToRequest(t,
		"item/commandExecution/requestApproval",
		`{"command":"rm -rf build"}`,
		`{"decision":"accept"}`,
	)
	if len(approval.Data) != 0 || approval.Status != "approved" {
		t.Fatalf("approval = %#v, want no recorded data", approval)
	}
}
