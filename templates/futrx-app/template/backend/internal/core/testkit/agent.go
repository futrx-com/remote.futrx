package testkit

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"app/internal/core/agent"
)

// Agent stands in for Remote. No test ever asks a real agent.
type Agent struct {
	mu      sync.Mutex
	asked   []Asked
	answers func(prompt string) (status int, output string)
}

// Asked is what the app sent.
type Asked struct {
	agent.Turn
	Tools []agent.Function `json:"tools"`
}

// Answers sets what it says from now on. Without it, it repeats the prompt.
func (a *Agent) Answers(answers func(prompt string) (status int, output string)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.answers = answers
}

// Asked gives everything it was asked so far.
func (a *Agent) Asked() []Asked {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]Asked(nil), a.asked...)
}

func startAgent(t *testing.T) (*Agent, *agent.Agent) {
	stand := &Agent{}
	reply := func(w http.ResponseWriter, status int, answer any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(answer)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/cli/catalog", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"harnesses": []agent.Harness{{ID: "codex", Label: "Codex", Stream: true, CustomTools: true, SystemPrompt: true, ReplaceTools: true,
			Accounts: []agent.Named{{ID: "default", Label: "Default"}},
			Models:   []agent.Model{{Named: agent.Named{ID: "test-model", Label: "Test model"}, Efforts: []string{"low", "high"}, UsualEffort: "low"}}}}})
	})
	mux.HandleFunc("POST /api/cli/complete", func(w http.ResponseWriter, r *http.Request) {
		var asked Asked
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		stand.mu.Lock()
		stand.asked = append(stand.asked, asked)
		n := len(stand.asked)
		answers := stand.answers
		stand.mu.Unlock()
		status, output := http.StatusOK, asked.Prompt
		if answers != nil {
			status, output = answers(asked.Prompt)
		}
		if status != http.StatusOK {
			reply(w, status, map[string]string{"error": output})
			return
		}
		id := asked.ChatID
		if id == "" {
			id = fmt.Sprintf("private-%d", n)
		}
		turn := fmt.Sprintf("turn-%d", n)
		if asked.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			for _, frame := range []map[string]string{
				{"type": "start", "chatId": id, "turnId": turn},
				{"type": "delta", "text": output},
				{"type": "done", "chatId": id, "turnId": turn},
			} {
				b, _ := json.Marshal(frame)
				fmt.Fprintf(w, "data: %s\n\n", b)
			}
			return
		}
		reply(w, status, map[string]string{"chatId": id, "turnId": turn, "output": output})
	})
	return stand, SocketAgent(t, mux)
}

// SocketAgent exercises the same Unix transport as the project service.
func SocketAgent(t *testing.T, handler http.Handler) *agent.Agent {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cli.sock")
	listener, err := net.Listen("unix", path)
	must(t, err)
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return agent.New(path)
}
