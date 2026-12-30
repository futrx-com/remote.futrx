package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"sync"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Completions runs CLI turns for a workspace identified by its host listener.
type Completions struct {
	private  *PrivateChats
	projects *projectservice.Service
	users    RegisteredUsers
	mu       sync.Mutex
	pending  map[string]pendingTool
}

// pendingTool holds one outstanding call for a single workspace stream.
type pendingTool struct {
	project, owner string
	answer         chan api.AgentToolResult
}

// RegisteredUsers checks that the current project member still has a login.
type RegisteredUsers interface {
	IsRegistered(context.Context, string) (bool, error)
}

// Completion identifies the conversation to continue and the completed turn.
type Completion struct {
	ChatID chat.ID `json:"chatId"`
	TurnID string  `json:"turnId"`
	Output string  `json:"output"`
}

// cliScope pins the current configuration during admission.
type cliScope struct {
	id                                              chat.ID
	project                                         chat.ProjectID
	provider                                        chat.Provider
	account, model, mode, approval, sandbox, effort string
}

// NewCompletions shares the same project, account and run checks as Remote.
func NewCompletions(private *PrivateChats, projects *projectservice.Service, users RegisteredUsers) *Completions {
	return &Completions{private: private, projects: projects, users: users, pending: map[string]pendingTool{}}
}

// scopeFor captures the execution settings checked again at launch.
func scopeFor(m chat.Meta) cliScope {
	return cliScope{m.ID, m.ProjectID, m.Provider, m.AccountID, m.Model, m.Mode, m.ApprovalPolicy, m.SandboxPolicy, m.ReasoningEffort}
}

// actor resolves a fresh non-admin identity for each request. Neither headers
// nor request data are sources of user or project identity.
func (c *Completions) actor(ctx context.Context, pid string) (Actor, error) {
	email, err := c.projects.WorkspaceMember(ctx, project.ID(pid))
	if err != nil {
		return Actor{}, run.ErrCLIGrant
	}
	if ok, err := c.users.IsRegistered(ctx, email); err != nil || !ok {
		return Actor{}, run.ErrCLIGrant
	}
	return Actor{Email: email}, nil
}

// Catalog discovers choices without requiring or creating a chat.
func (c *Completions) Catalog(ctx context.Context, pid string) ([]api.AgentHarness, error) {
	a, err := c.actor(ctx, pid)
	if err != nil {
		return nil, err
	}
	choices, err := c.private.CatalogForScope(ctx, chat.ProjectID(pid), a)
	if current, check := c.actor(ctx, pid); check != nil || current != a {
		return nil, run.ErrCLIGrant
	}
	return choices, err
}

// conversation limits continuations to this project and checks choices before
// creating any history. The first turn establishes a new chat's defaults.
func (c *Completions) conversation(ctx context.Context, pid, id string, a Actor, selection api.AgentSelection) (chat.Meta, error) {
	if id != "" {
		if !chat.ValidID(chat.ID(id)) {
			return chat.Meta{}, run.ErrCLIGrant
		}
		m, err := c.private.Get(ctx, chat.ID(id))
		if err != nil || m.ProjectID != chat.ProjectID(pid) || m.PrivateOwner != a.Email || m.ApplicationInstanceID != "" || m.SetupRepair {
			return chat.Meta{}, run.ErrCLIGrant
		}
		return m, nil
	}
	return c.private.Create(ctx, a, "", chat.Meta{ProjectID: chat.ProjectID(pid)}, selection)
}

// History returns a bounded page of prompts and replies for the Futrx app's UI.
// The private store is never enumerated by the HTTP API.
func (c *Completions) History(ctx context.Context, pid, id string, before int64) (chat.EventPage, error) {
	a, err := c.actor(ctx, pid)
	if err != nil || id == "" {
		return chat.EventPage{}, run.ErrCLIGrant
	}
	m, err := c.conversation(ctx, pid, id, a, api.AgentSelection{})
	if err != nil {
		return chat.EventPage{}, err
	}
	page, err := c.private.EventPage(ctx, m.ID, chat.EventPageQuery{Limit: 200, BeforeSeq: before})
	if err != nil {
		return chat.EventPage{}, err
	}
	if current, check := c.actor(ctx, pid); check != nil || current != a {
		return chat.EventPage{}, run.ErrCLIGrant
	}
	messages := make([]chat.Event, 0, len(page.Events))
	for _, e := range page.Events {
		if e.Type == "user" || e.Type == "assistant_text" {
			messages = append(messages, chat.Event{Type: e.Type, Text: e.Text, Seq: e.Seq, T: e.T, TurnID: e.TurnID})
		}
	}
	page.Events = messages
	return page, nil
}

// Complete returns the final turn and optionally streams visible text and
// function calls while it runs. Cancellation follows the HTTP request.
func (c *Completions) Complete(ctx context.Context, pid, id, prompt string, selection api.AgentSelection, overrides *api.AgentOverrides, write func(api.AgentStreamEvent) error) (Completion, error) {
	if len(prompt) > 32<<10 || strings.TrimSpace(prompt) == "" {
		return Completion{}, run.ErrCLIInput
	}
	ctx, cancel := context.WithTimeout(ctx, run.CLICompletionTimeout)
	defer cancel()
	a, err := c.actor(ctx, pid)
	if err != nil {
		return Completion{}, err
	}
	ctx = accountActorContext(ctx, StartInput{Actor: a})
	if overrides != nil && id == "" {
		choices, err := c.private.CatalogForScope(ctx, chat.ProjectID(pid), a)
		if err != nil {
			return Completion{}, err
		}
		provider := selection.Harness
		if provider == "" && len(choices) > 0 {
			provider = choices[0].Harness
		}
		if err = validateOverrides(choices, provider, overrides, write != nil); err != nil {
			return Completion{}, err
		}
	}
	m, err := c.conversation(ctx, pid, id, a, selection)
	if errors.Is(err, coreaccess.ErrDenied) || errors.Is(err, chat.ErrProjectMembershipRequired) {
		return Completion{}, run.ErrCLIGrant
	}
	if err != nil {
		return Completion{}, err
	}
	if current, check := c.actor(ctx, pid); check != nil || current != a {
		return Completion{}, run.ErrCLIGrant
	}
	if id == "" {
		selection = api.AgentSelection{}
	}
	scope := scopeFor(m)
	h, err := c.private.runs.Start(StartInput{
		Overrides: overrides, Stream: write != nil, Selection: selection, ChatID: m.ID, Actor: a, ParentContext: ctx,
		Prompt: prompt, cliScope: &scope, fromWorkspace: true,
	}, nil)
	if errors.Is(err, coreaccess.ErrDenied) {
		return Completion{}, run.ErrCLIGrant
	}
	if err != nil {
		return Completion{}, err
	}
	if write != nil {
		if err := h.Pump(ctx, func(e api.AgentStreamEvent) (api.AgentToolResult, error) {
			if e.Type == "tool_call" {
				return c.call(ctx, pid, a, e, write)
			}
			return api.AgentToolResult{}, write(e)
		}); err != nil {
			return Completion{}, err
		}
	}
	select {
	case result := <-h.Done:
		return Completion{ChatID: m.ID, TurnID: h.TurnID, Output: result.Output}, result.Err
	case <-ctx.Done():
		return Completion{}, ctx.Err()
	}
}

// call replaces the native RPC ID with a one-use, unpredictable ID. A client
// can only return text, never an approval or a raw provider response.
func (c *Completions) call(ctx context.Context, pid string, actor Actor, e api.AgentStreamEvent, write func(api.AgentStreamEvent) error) (api.AgentToolResult, error) {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return api.AgentToolResult{}, err
	}
	e.CallID = hex.EncodeToString(key[:])
	reply := make(chan api.AgentToolResult, 1)
	c.mu.Lock()
	c.pending[e.CallID] = pendingTool{project: pid, owner: actor.Email, answer: reply}
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, e.CallID); c.mu.Unlock() }()
	if err := write(e); err != nil {
		return api.AgentToolResult{}, err
	}
	select {
	case result := <-reply:
		return result, nil
	case <-ctx.Done():
		return api.AgentToolResult{}, ctx.Err()
	}
}

// ToolResult accepts one reply on the originating project's socket.
func (c *Completions) ToolResult(ctx context.Context, pid, id string, result api.AgentToolResult) error {
	if len(result.Output) > 64<<10 {
		return run.ErrCLIOverrides
	}
	actor, err := c.actor(ctx, pid)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	pending, ok := c.pending[id]
	if !ok || pending.project != pid || pending.owner != actor.Email {
		return run.ErrCLIGrant
	}
	delete(c.pending, id)
	pending.answer <- result
	return nil
}
