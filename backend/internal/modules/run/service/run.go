package service

import (
	"context"
	"encoding/json"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
)

// Actor is supplied by the authenticated socket or the stored schedule owner.
// Never elevate scheduled runs to system or trust Actor.IsAdmin for RBAC.
type Actor struct {
	Email   string
	IsAdmin bool
}

// StartInput is one request to run the chat's agent on a prompt.
type StartInput struct {
	ChatID chat.ID
	Prompt string
	Actor  Actor
	// TimeZone is the sender's IANA timezone, read from their browser when
	// they sent the prompt. It is empty for a prompt no browser sent, such as
	// a scheduled task or an application turn.
	TimeZone              string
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
