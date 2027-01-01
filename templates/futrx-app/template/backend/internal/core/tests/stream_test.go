package tests

import (
	"app/internal/core/agent"
	"app/internal/core/testkit"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestRemoteToolStream(t *testing.T) {
	calls := make(chan bool, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/cli/complete", func(w http.ResponseWriter, r *http.Request) {
		var input testkit.Asked
		if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Tools) != 1 || !input.Stream || input.SystemPrompt == "" {
			t.Error("wrong overrides")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintln(w, `data: {"type":"start","chatId":"private","turnId":"test"}`)
		fmt.Fprintln(w, `data: {"type":"delta","text":"par"}`)
		if input.Prompt == "cut" {
			return
		}
		if input.Prompt == "error" {
			fmt.Fprintln(w, `data: {"type":"error","text":"failure"}`)
			return
		}
		fmt.Fprintln(w, `data: {"type":"tool_call","callId":"once","name":"read","arguments":{"part":1}}`)
		w.(http.Flusher).Flush()
		select {
		case <-calls:
		case <-r.Context().Done():
			return
		}
		fmt.Fprintln(w, `data: {"type":"delta","text":"ts"}`)
		fmt.Fprintln(w, `data: {"type":"done","chatId":"private","turnId":"test"}`)
	})
	mux.HandleFunc("POST /api/cli/tool-result", func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			CallID, Output string
			IsError        bool
		}
		if json.NewDecoder(r.Body).Decode(&v) != nil || v.CallID != "once" || v.IsError || v.Output != "section" {
			t.Error("invalid tool response")
		}
		w.WriteHeader(204)
		calls <- true
	})
	a := testkit.SocketAgent(t, mux)
	fn := agent.Function{Name: "read", Description: "get section", Parameters: json.RawMessage(`{"type":"object"}`), Invoke: func(raw json.RawMessage) (string, bool) { return "section", string(raw) == `{"part":1}` }}
	for _, p := range []string{"cut", "error", "ok"} {
		v, err := a.Ask(t.Context(), agent.Turn{Prompt: p, SystemPrompt: "test"}, fn)
		if p == "ok" {
			if err != nil || v.Output != "parts" || v.ChatID != "private" {
				t.Fatal(v, err)
			}
		} else if !errors.Is(err, agent.ErrFailed) || v.Output != "" || agent.NotStarted(err) {
			t.Fatal("partial output or automatic retry")
		}
	}
}
