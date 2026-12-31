// Package agent talks to the project-local FutrX API. Remote authenticates the
// workspace socket and rechecks the owner and selected account on each call.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"app/internal/core/config"
	"app/internal/core/problem"
)

const (
	Workspace = "/workspace/.remote-cli.sock"
	MaxPrompt = 32 << 10
	maxAnswer = 8 << 20
	longest   = 5*time.Minute + 30*time.Second
)

var (
	ErrNotConnected = problem.Unavailable("The Remote workspace socket is unavailable. Check that the project is running and refresh.")
	ErrRefused      = problem.Unavailable("Remote denied access. The project needs one registered member and an available account. If only this conversation fails, start a new chat.")
	ErrBusy         = problem.Unavailable("Remote is busy with this chat or project. Try again shortly.")
	ErrAway         = problem.Unavailable("Remote is temporarily unavailable. Try again in a few minutes.")
	ErrTooLong      = problem.Invalid("That is too long for the agent. Make it shorter.")
	ErrEmptyPrompt  = problem.Invalid("The question and the agent instructions both need text.")
	ErrChoice       = problem.Invalid("Check the agent, account, model and thinking level in Settings. Remote could not use this selection.")
	ErrFailed       = problem.Unavailable("The turn did not finish. Check the account in Remote before retrying.")
	ErrTimeout      = problem.Unavailable("Remote timed out. Check this conversation before retrying.")
	ErrEmpty        = problem.Unavailable("No agent accounts are available. Sign in to an agent in Remote and refresh.")
	ErrTools        = problem.Invalid("Choose an agent in Settings that can turn off workspace tools.")
)

type Choice struct {
	Harness string `json:"harness,omitempty"`
	Model   string `json:"model,omitempty"`
	Effort  string `json:"reasoningEffort,omitempty"`
	Account string `json:"accountId,omitempty"`
}

type Harness struct {
	ID           string  `json:"harness"`
	Label        string  `json:"label"`
	Accounts     []Named `json:"accounts"`
	Models       []Model `json:"models"`
	Stream       bool    `json:"stream"`
	SystemPrompt bool    `json:"systemPrompt"`
	ReplaceTools bool    `json:"replaceTools"`
	CustomTools  bool    `json:"customTools"`
}

type Named struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Model struct {
	Named
	Efforts     []string `json:"reasoningEfforts"`
	UsualEffort string   `json:"defaultReasoningEffort,omitempty"`
}

type Agent struct{ client *http.Client }

// From is lazy. Apps without AI never access the socket. Sample previews
// must never display real accounts or spend the owner's subscription.
func From(cfg config.Config) *Agent {
	if cfg.Preview {
		return New("")
	}
	return New(Workspace)
}

// New only dials a Unix socket. The HTTP host is a placeholder, never a proxy target.
func New(socket string) *Agent {
	if socket == "" {
		return &Agent{}
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		IdleConnTimeout: 30 * time.Second,
	}
	return &Agent{client: &http.Client{
		Transport: transport, Timeout: longest,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Only pre-admission errors are safe to retry automatically.
func NotStarted(err error) bool { return errors.Is(err, ErrBusy) || errors.Is(err, ErrAway) }

// Discovery never creates a chat or consumes a turn.
func (a *Agent) Choices(ctx context.Context) ([]Harness, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var reply struct {
		Harnesses []Harness `json:"harnesses"`
	}
	err := a.call(ctx, "catalog", nil, &reply)
	if errors.Is(err, context.DeadlineExceeded) {
		err = ErrAway
	}
	return reply.Harnesses, err
}

// Turn is constructed on the server. Keep ChatID and SystemPrompt out of user input.
type Turn struct {
	Choice
	Prompt       string `json:"prompt"`
	ChatID       string `json:"chatId,omitempty"`
	SystemPrompt string `json:"systemPrompt"`
	Stream       bool   `json:"stream,omitempty"`
}

// Tools is always an array on the wire. The backend decides which functions exist.
type request struct {
	Turn
	Tools []Function `json:"tools"`
}

// Reply belongs to the job. Keep both IDs on the server.
type Reply struct {
	ChatID string `json:"chatId"`
	TurnID string `json:"turnId"`
	Output string `json:"output"`
}

// Ask is for jobs only. The caller supplies instructions and any app functions.
// Each turn explicitly removes the agent's built-in tools, including follow-ups.
func (a *Agent) Ask(ctx context.Context, turn Turn, functions ...Function) (Reply, error) {
	if strings.TrimSpace(turn.SystemPrompt) == "" || strings.TrimSpace(turn.Prompt) == "" {
		return Reply{}, ErrEmptyPrompt
	}
	if len(turn.SystemPrompt) > MaxPrompt || len(turn.Prompt) > MaxPrompt {
		return Reply{}, ErrTooLong
	}
	if functions == nil {
		functions = []Function{}
	}
	turn.Stream = turn.Stream || len(functions) > 0
	body := request{Turn: turn, Tools: functions}
	var reply Reply
	var err error
	if turn.Stream {
		reply, err = a.stream(ctx, body)
	} else {
		err = a.call(ctx, "complete", body, &reply)
	}
	if err != nil {
		return Reply{}, err
	}
	if reply.ChatID == "" || reply.TurnID == "" || (turn.ChatID != "" && turn.ChatID != reply.ChatID) {
		return Reply{}, ErrFailed
	}
	return reply, nil
}

func (a *Agent) request(ctx context.Context, route string, body any) (*http.Response, error) {
	if a.client == nil {
		return nil, ErrNotConnected
	}
	method := http.MethodGet
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, ErrFailed
		}
		method = http.MethodPost
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://localhost/api/cli/"+route, reader)
	if err != nil {
		return nil, ErrFailed
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := a.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return nil, ErrNotConnected
		}
		if method == http.MethodGet {
			return nil, ErrAway
		}
		return nil, ErrFailed
	}
	if response.StatusCode != http.StatusOK && !(route == "tool-result" && response.StatusCode == http.StatusNoContent) {
		response.Body.Close()
		return nil, meaning(response.StatusCode)
	}
	return response, nil
}

func (a *Agent) call(ctx context.Context, route string, body, answer any) error {
	response, err := a.request(ctx, route, body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer+1))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || len(data) > maxAnswer || json.Unmarshal(data, answer) != nil {
		return ErrFailed
	}
	return nil
}

func meaning(status int) error {
	switch status {
	case 400:
		return ErrChoice
	case 401, 403, 404:
		return ErrRefused
	case 409:
		return ErrBusy
	case 503:
		return ErrAway
	case 504:
		return ErrTimeout
	}
	return ErrFailed
}
