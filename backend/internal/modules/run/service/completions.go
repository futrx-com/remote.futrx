package service

import (
	"context"
	"crypto/rand"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Completions delegates project chat turns to trusted server processes.
type Completions struct {
	access   *chatservice.AccessService
	runs     *Service
	projects *projectservice.Service
}

// cliGrant identifies one delegated project chat.
type cliGrant struct {
	email   string
	project project.ID
	id      chat.ID
}

// cliScope pins the current configuration during admission.
type cliScope struct {
	id                                              chat.ID
	project                                         chat.ProjectID
	provider                                        chat.Provider
	account, model, mode, approval, sandbox, effort string
}

// NewCompletions uses the durable project secret store across restarts.
func NewCompletions(access *chatservice.AccessService, runs *Service, projects *projectservice.Service) *Completions {
	return &Completions{access: access, runs: runs, projects: projects}
}

// scopeFor captures the execution settings checked again at launch.
func scopeFor(m chat.Meta) cliScope {
	return cliScope{m.ID, m.ProjectID, m.Provider, m.AccountID, m.Model, m.Mode, m.ApprovalPolicy, m.SandboxPolicy, m.ReasoningEffort}
}

// Delegate enables or disables one project chat. Only the environment
// variable name is returned. The credential stays in project secrets.
func (c *Completions) Delegate(ctx context.Context, a Actor, chatID string, revoke bool) (string, error) {
	id := chat.ID(chatID)
	if c.projects == nil || a.Email == "" || !chat.ValidID(id) {
		return "", run.ErrCLIGrant
	}
	m, err := c.access.Get(ctx, id, a.Email, a.IsAdmin)
	if err != nil || m.ProjectID == "" || m.SetupRepair {
		return "", run.ErrCLIGrant
	}
	pid := project.ID(m.ProjectID)
	key := run.CLISecretPrefix + chatID
	if revoke {
		return "", c.projects.DeleteDelegatedSecret(ctx, pid, key)
	}
	token := string(pid) + "." + chatID + "." + rand.Text()
	return key, c.projects.SetDelegatedSecret(ctx, pid, key, token, a.Email)
}

// lookup treats both ID prefixes as untrusted routing hints. Only an exact
// credential match can recover the owner from host-managed metadata.
func (c *Completions) lookup(token string) (cliGrant, error) {
	pid, rest, _ := strings.Cut(token, ".")
	id, nonce, ok := strings.Cut(rest, ".")
	if c.projects == nil || !ok || nonce == "" || !project.ValidID(project.ID(pid)) || !chat.ValidID(chat.ID(id)) {
		return cliGrant{}, run.ErrCLIGrant
	}
	owner := c.projects.DelegatedOwner(project.ID(pid), run.CLISecretPrefix+id, token)
	if owner == "" {
		return cliGrant{}, run.ErrCLIGrant
	}
	return cliGrant{owner, project.ID(pid), chat.ID(id)}, nil
}

// Owner supplies the identity for the normal registration and role checks.
func (c *Completions) Owner(token string) (string, error) {
	g, err := c.lookup(token)
	return g.email, err
}

// Complete waits for one ordinary turn. Cancellation follows the HTTP request.
func (c *Completions) Complete(ctx context.Context, a Actor, token, prompt string, selection api.AgentSelection) (string, string, error) {
	if len(prompt) > 32<<10 || strings.TrimSpace(prompt) == "" {
		return "", "", run.ErrCLIInput
	}
	m, err := c.authorized(ctx, a, token)
	if err != nil {
		return "", "", err
	}
	scope := scopeFor(m)
	ctx, cancel := context.WithTimeout(ctx, run.CLICompletionTimeout)
	defer cancel()
	h, err := c.runs.Start(StartInput{Selection: selection, ChatID: m.ID, Actor: a, ParentContext: ctx, Prompt: prompt, cliScope: &scope}, nil)
	if err != nil {
		return "", "", err
	}
	select {
	case result := <-h.Done:
		return h.TurnID, result.Output, result.Err
	case <-ctx.Done():
		return h.TurnID, "", ctx.Err()
	}
}

// authorized checks current membership and the delegated chat configuration.
func (c *Completions) authorized(ctx context.Context, a Actor, token string) (chat.Meta, error) {
	g, err := c.lookup(token)
	if err != nil || g.email != a.Email {
		return chat.Meta{}, run.ErrCLIGrant
	}
	m, err := c.access.Get(ctx, g.id, a.Email, a.IsAdmin)
	if err != nil || m.SetupRepair || project.ID(m.ProjectID) != g.project {
		return chat.Meta{}, run.ErrCLIGrant
	}
	return m, nil
}

// Catalog discovers choices only within the delegated project.
func (c *Completions) Catalog(ctx context.Context, a Actor, token string) ([]api.AgentHarness, error) {
	m, err := c.authorized(ctx, a, token)
	if err != nil {
		return nil, err
	}
	return c.runs.Catalog(ctx, m.ID, a)
}
