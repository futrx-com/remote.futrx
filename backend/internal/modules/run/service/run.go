package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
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
	Overrides             *api.AgentOverrides
	Stream                bool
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
	events  <-chan api.AgentStreamEvent
	answers chan<- harnessservice.InteractionResponse
	ID      uint64
	TurnID  string
	Done    <-chan RunResult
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

// Pump forwards just this turn's deltas and validated function calls. Replies
// go to the original run's queue, never a later turn on the same chat.
func (h RunHandle) Pump(ctx context.Context, handler api.AgentStreamHandler) error {
	if h.events == nil || handler == nil {
		return run.ErrCLIStreamRequired
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e, ok := <-h.events:
			if !ok {
				return nil
			}
			reply, err := handler(e)
			if err != nil {
				return err
			}
			if e.Type != "tool_call" {
				continue
			}
			if len(reply.Output) > 64<<10 {
				return run.ErrCLIOverrides
			}
			raw, err := json.Marshal(reply)
			if err != nil {
				return err
			}
			select {
			case h.answers <- harnessservice.InteractionResponse{ID: e.CallID, Result: raw}:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
}

// publishStream filters provider-specific events before they leave the host.
// Bound backpressure so a stalled reader cannot block a provider indefinitely.
func publishStream(ctx context.Context, events chan<- api.AgentStreamEvent, overrides *api.AgentOverrides, ev ChatEvent) error {
	var e api.AgentStreamEvent
	switch {
	case ev.Type == "assistant_text" && ev.Text != "":
		e = api.AgentStreamEvent{Type: "delta", Text: ev.Text}
	case ev.Type == "interaction_request" && overrides != nil:
		var call struct {
			Name      string
			Arguments json.RawMessage
		}
		if ev.Name != "app/tool" || ev.ID == "" || json.Unmarshal(ev.Input, &call) != nil || len(call.Arguments) == 0 || len(call.Arguments) > 64<<10 || call.Arguments[0] != '{' || !slices.ContainsFunc(overrides.Tools, func(t api.AgentTool) bool { return t.Name == call.Name }) {
			return run.ErrCLIOverrides
		}
		e = api.AgentStreamEvent{Type: "tool_call", CallID: ev.ID, Name: call.Name, Arguments: call.Arguments}
	default:
		return nil
	}
	select {
	case events <- e:
		return nil
	default:
	}
	timer := time.NewTimer(10 * time.Second)
	defer timer.Stop()
	select {
	case events <- e:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errors.New("agent stream reader stalled")
	}
}
