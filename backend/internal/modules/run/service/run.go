package service

import (
	"context"
	"encoding/json"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// Actor is supplied by the authenticated socket or the stored schedule owner.
// Never elevate scheduled runs to system or trust Actor.IsAdmin for RBAC.
type Actor struct {
	Email   string
	IsAdmin bool
}

// StartInput is one request to run the chat's agent on a prompt.
type StartInput struct {
	Selection             api.AgentSelection
	cliScope              *cliScope
	fromWorkspace         bool
	ChatID                chat.ID
	Prompt                string
	Actor                 Actor
	ApplicationInstanceID string
	ApplicationID         string
	ApplicationRequestID  string
	ApplicationContext    json.RawMessage
	ParentContext         context.Context
}

// RunResult is how a run ended: the assistant text it streamed and its
// error, if any.
type RunResult struct {
	Output string
	Err    error
}

// RunHandle identifies a started run. Done receives its result and is closed
// once the chat is idle again.
type RunHandle struct {
	ID     uint64
	TurnID string
	Done   <-chan RunResult
}

// accountActorContext marks ctx with the run's actor for account checks and
// the audit log. The actor comes from the authenticated socket or the stored
// schedule owner; it is never elevated to the system actor.
func accountActorContext(ctx context.Context, input StartInput) context.Context {
	ctx = audit.EnsureCaller(ctx, audit.Caller{Actor: audit.Actor{Email: input.Actor.Email, IsAdmin: input.Actor.IsAdmin}})
	return coreaccess.ContextWithActor(ctx, coreaccess.UserActor(input.Actor.Email))
}

// applyCLI overlays validated choices on a run-local copy of the chat.
func (in StartInput) applyCLI(m *chat.Meta) {
	v := in.Selection
	if v.Harness != "" && v.Harness != string(m.Provider) {
		m.Provider = chat.Provider(v.Harness)
		m.Model, m.AccountID, m.ReasoningEffort, m.ServiceTier = "", "", "", ""
	}
	if v.Model != "" && v.Model != m.Model {
		m.Model, m.ReasoningEffort, m.ServiceTier = v.Model, "", ""
	}
	if v.AccountID != "" {
		m.AccountID = v.AccountID
		if v.AccountID == "default" {
			m.AccountID = ""
		}
	}
	if v.ReasoningEffort != "" {
		m.ReasoningEffort = v.ReasoningEffort
	}
}
