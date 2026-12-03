package codexharness

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func TestStagedHandoffWaitsForEveryAckOnIsolatedFork(t *testing.T) {
	prefix := strings.Repeat("x", maxTurnInputChars-1) + "🙂 tail"
	req := harness.RunRequest{Provider: harness.ProviderCodex, ResumeID: "original", HistoryPrefix: prefix, Prompt: "live question"}
	run := newAppServerRun(context.Background(), nil, req, "Codex", func(harness.Event) {})
	run.eventParser = newAppServerEventParser(req, "Codex")
	var wire bytes.Buffer
	run.process.encoder = json.NewEncoder(&wire)
	run.handleResponse(appServerInitializeRequestID, nil)
	var init, fork appServerEnvelope
	dec := json.NewDecoder(&wire)
	if dec.Decode(&init) != nil || dec.Decode(&fork) != nil || fork.Method != "thread/fork" {
		t.Fatal("staging would mutate the original receiver")
	}
	run.handleResponse(appServerThreadRequestID, json.RawMessage(`{"thread":{"id":"isolated"},"model":"gpt-test"}`))
	var got strings.Builder
	for i := 0; i < 2; i++ {
		var frame struct {
			Method string
			Params struct {
				ThreadID string
				Items    []struct {
					Role    string
					Content []struct{ Text string }
				}
			}
		}
		if err := dec.Decode(&frame); err != nil || frame.Method != "thread/inject_items" || frame.Params.ThreadID != "isolated" || len(frame.Params.Items) != 1 {
			t.Fatalf("wrong import frame %d: %v", i, err)
		}
		item := frame.Params.Items[0]
		if item.Role != "user" || len(item.Content) != 1 {
			t.Fatal("foreign content promoted or missing")
		}
		got.WriteString(item.Content[0].Text)
		if wire.Len() != 0 {
			t.Fatal("advanced before acknowledgement")
		}
		run.handleResponse(appServerInjectRequestID, json.RawMessage(`{}`))
	}
	var turn struct {
		Method string
		Params appServerTurnParams
	}
	if err := dec.Decode(&turn); err != nil || turn.Method != "turn/start" || len(turn.Params.Input) != 1 || turn.Params.Input[0].Text != req.Prompt || got.String() != prefix || wire.Len() != 0 {
		t.Fatal("history or final prompt changed")
	}
}
