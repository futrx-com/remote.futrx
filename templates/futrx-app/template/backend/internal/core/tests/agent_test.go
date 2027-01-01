package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"app/internal/core/agent"
	"app/internal/core/config"
	"app/internal/core/testkit"
)

func TestAskingTheAgent(t *testing.T) {
	kit := testkit.Start(t)
	choice := agent.Choice{Harness: "codex", Model: "test-model", Effort: "high"}
	turn := agent.Turn{Prompt: "Hello", Choice: choice, SystemPrompt: "Test agent."}
	answer, err := kit.App.Agent.Ask(t.Context(), turn)
	if err != nil || answer.Output != "Hello" || answer.ChatID != "private-1" || answer.TurnID != "turn-1" {
		t.Fatalf("got %+v, %v", answer, err)
	}
	if asked := kit.Agent.Asked(); len(asked) != 1 || asked[0].Choice != choice {
		t.Errorf("it was asked %+v", asked)
	}
	choices, err := kit.App.Agent.Choices(t.Context())
	if err != nil || len(choices) != 1 || choices[0].Models[0].ID != "test-model" || choices[0].Models[0].Efforts[1] != "high" {
		t.Errorf("got %+v, %v", choices, err)
	}
	if _, err := kit.App.Agent.Ask(t.Context(), agent.Turn{Prompt: strings.Repeat("a", agent.MaxPrompt+1), SystemPrompt: "test"}); !errors.Is(err, agent.ErrTooLong) {
		t.Errorf("a prompt that is too long gave %v", err)
	}
	for status, want := range map[int]error{400: agent.ErrChoice, 401: agent.ErrRefused, 403: agent.ErrRefused, 409: agent.ErrBusy, 502: agent.ErrFailed, 503: agent.ErrAway, 504: agent.ErrTimeout} {
		kit.Agent.Answers(func(string) (int, string) { return status, "no" })
		_, err := kit.App.Agent.Ask(t.Context(), turn)
		if !errors.Is(err, want) || agent.NotStarted(err) != (status == 409 || status == 503) {
			t.Errorf("%d gave %v", status, err)
		}
	}
	if _, err := agent.New("").Ask(t.Context(), turn); !errors.Is(err, agent.ErrNotConnected) {
		t.Errorf("without a socket it gave %v", err)
	}
	if _, err := agent.New(filepath.Join(t.TempDir(), "missing.sock")).Ask(t.Context(), turn); !errors.Is(err, agent.ErrNotConnected) {
		t.Errorf("without Remote it gave %v", err)
	}
}

// The words Remote's documentation uses. A field it doesn't know makes it refuse everything.
func TestWhatRemoteReceives(t *testing.T) {
	stopped := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/cli/complete", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if r.Header.Get("Authorization") != "" || r.Host != "localhost" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if body["prompt"] == "slow" {
			<-r.Context().Done()
			close(stopped)
			return
		}
		text, _ := json.Marshal(body)
		json.NewEncoder(w).Encode(map[string]string{"chatId": "chat", "turnId": "1", "output": string(text)})
	})
	mux.HandleFunc("GET /api/cli/catalog", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	mux.HandleFunc("/elsewhere", func(http.ResponseWriter, *http.Request) { t.Error("it followed a redirect outside the socket") })
	remote := testkit.SocketAgent(t, mux)
	for want, choice := range map[string]agent.Choice{
		`{"prompt":"Hello","systemPrompt":"Test","tools":[]}`:                                                                           {},
		`{"accountId":"work","harness":"codex","model":"m","prompt":"Hello","reasoningEffort":"high","systemPrompt":"Test","tools":[]}`: {Harness: "codex", Model: "m", Effort: "high", Account: "work"},
	} {
		if got, err := remote.Ask(t.Context(), agent.Turn{Prompt: "Hello", Choice: choice, SystemPrompt: "Test"}); err != nil || got.Output != want {
			t.Errorf("sent %s, %v", got.Output, err)
		}
	}
	if _, err := remote.Choices(t.Context()); !errors.Is(err, agent.ErrFailed) {
		t.Errorf("a redirect gave %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := remote.Ask(ctx, agent.Turn{Prompt: "slow", SystemPrompt: "Test"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stopping gave %v", err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Error("Remote never heard that it should stop")
	}
}

func TestAgentConversations(t *testing.T) {
	kit := testkit.Start(t)
	ctx := t.Context()
	catalog, err := kit.App.Agent.Choices(ctx)
	if err != nil || len(kit.Agent.Asked()) != 0 {
		t.Fatal("catalog lookup should use no turns", err)
	}
	choice, h, err := agent.Resolve(catalog, agent.Choice{})
	if err != nil || !h.Stream || !h.CustomTools {
		t.Fatal("missing catalog capabilities", err)
	}
	turn := agent.Turn{Prompt: "Hello", SystemPrompt: "Answer briefly.", Choice: choice}
	first, err := kit.App.Agent.Ask(ctx, turn)
	if err != nil {
		t.Fatal(err)
	}
	second, err := kit.App.Agent.Ask(ctx, turn)
	if err != nil || second.ChatID == first.ChatID {
		t.Fatal("independent chat reused a conversation", err)
	}
	turn.ChatID, turn.Stream = first.ChatID, true
	next, err := kit.App.Agent.Ask(ctx, turn)
	if err != nil || next.ChatID != first.ChatID || next.TurnID == first.TurnID || next.Output != "Hello" {
		t.Fatal("follow-up failed", err)
	}
	for i, sent := range kit.Agent.Asked() {
		if sent.ChatID != []string{"", "", first.ChatID}[i] || sent.SystemPrompt != turn.SystemPrompt || sent.Tools == nil || len(sent.Tools) > 0 {
			t.Errorf("incorrect conversation or missing restrictions on turn %d", i)
		}
	}
}

func TestAgentSafeguards(t *testing.T) {
	kit := testkit.Start(t)
	for _, turn := range []agent.Turn{{Prompt: "Hello"}, {Prompt: " ", SystemPrompt: "Test"}} {
		if _, err := kit.App.Agent.Ask(t.Context(), turn); !errors.Is(err, agent.ErrEmptyPrompt) {
			t.Fatalf("empty input gave %v", err)
		}
	}
	if len(kit.Agent.Asked()) != 0 {
		t.Fatal("invalid instructions reached the socket")
	}
	preview := agent.From(config.Config{Preview: true})
	if _, err := preview.Choices(t.Context()); !errors.Is(err, agent.ErrNotConnected) {
		t.Fatal("sample preview can access real accounts", err)
	}
}

func TestCatalogSelection(t *testing.T) {
	basic := agent.Harness{ID: "limited", Accounts: []agent.Named{{ID: "default"}}}
	capable := agent.Harness{ID: "capable", SystemPrompt: true, ReplaceTools: true, Accounts: []agent.Named{{ID: "second"}, {ID: "default"}}, Models: []agent.Model{
		{Named: agent.Named{ID: "manual"}}, {Named: agent.Named{ID: ""}, Efforts: []string{"medium", "high"}, UsualEffort: "medium"},
	}}
	catalogs := []agent.Harness{basic, capable}
	c, _, e := agent.Resolve(catalogs, agent.Choice{})
	if e != nil || c.Account != "default" || c.Model != "" || c.Harness != "capable" || c.Effort != "medium" {
		t.Fatal("incorrect defaults", c, e)
	}
	for _, bad := range []agent.Choice{{Harness: "limited"}, {Harness: "missing"}, {Account: "gone"}, {Model: "unavailable"}, {Effort: "extreme"}} {
		if _, _, e = agent.Resolve(catalogs, bad); e == nil {
			t.Fatal("silently changed selection")
		}
	}
	if _, _, e = agent.Resolve(nil, agent.Choice{}); e != agent.ErrEmpty {
		t.Fatal("missing accounts")
	}
}
