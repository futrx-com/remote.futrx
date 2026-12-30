package service

import (
	"context"
	"errors"
	"strings"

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
	return &Completions{private: private, projects: projects, users: users}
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

// Complete waits for one ordinary turn. Cancellation follows the HTTP request.
func (c *Completions) Complete(ctx context.Context, pid, id, prompt string, selection api.AgentSelection) (Completion, error) {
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
		Selection: selection, ChatID: m.ID, Actor: a, ParentContext: ctx,
		Prompt: prompt, cliScope: &scope, fromWorkspace: true,
	}, nil)
	if errors.Is(err, coreaccess.ErrDenied) {
		return Completion{}, run.ErrCLIGrant
	}
	if err != nil {
		return Completion{}, err
	}
	select {
	case result := <-h.Done:
		return Completion{ChatID: m.ID, TurnID: h.TurnID, Output: result.Output}, result.Err
	case <-ctx.Done():
		return Completion{}, ctx.Err()
	}
}
