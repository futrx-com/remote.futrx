package adapter

import (
	"encoding/json"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Event is one thing a Protocol decoded from the CLI. Lifecycle events
// (session, turns, interactions, background jobs, failure) drive the
// platform's Lifecycle; EventContent carries everything the chat shows as a
// normalized service.Event.
type Event struct {
	Kind EventKind
	// Content is the chat event of EventContent: text, reasoning, tool
	// calls, usage, quota, or native context.
	Content *service.Event
	// Background identifies a late tool result that belongs to a completed turn.
	Background bool
	// SessionID is the native session of EventSessionIdentified, used to
	// resume or fork it.
	SessionID string
	// Model is the model an EventSessionIdentified's session runs, when the
	// CLI names it, such as the one it picked for a run that chose none.
	Model string
	// TurnID names the turn of a turn event when the CLI has one.
	TurnID string
	// Origin says who started an EventTurnStarted. Empty lets the Lifecycle
	// infer it from the input it was sent.
	Origin TurnOrigin
	// Interrupted marks an EventTurnCompleted that stopped on an interrupt.
	Interrupted bool
	// Usage is the token usage of an EventTurnCompleted, or of an
	// EventFailed when the CLI reported what the failed turn spent.
	Usage *service.Usage
	// ContextTokens is the size of an EventTurnCompleted's last main-thread
	// inference, input and cache included, which a handoff measures.
	ContextTokens int64
	// Checkpoint is an EventTurnCompleted's native cursor for an exact fork.
	Checkpoint string
	// JobID names the background job of EventJobStarted and
	// EventJobFinished.
	JobID string
	// Interaction is the request of EventInteractionRequested, or the
	// request an EventInteractionResolved closes.
	Interaction *Interaction
	// Err is EventFailed's typed error when the protocol recognized it, such
	// as service.ErrContextLimit.
	Err error
	// Message is EventFailed's explanation.
	Message string
}

// EventKind names what an Event reports, such as EventTurnCompleted.
type EventKind string

// TurnOrigin says who started a turn: OriginUser or OriginAgent.
type TurnOrigin string

// Interaction is a request the CLI makes during a turn, such as an approval
// or a question, which the platform answers with an InputAnswer. The chat
// shows it as a card from Method, Payload, and Kind, and closes the card
// with Status and Answers.
type Interaction struct {
	// ID is the native request ID; InputAnswer names it.
	ID string
	// Method is the native request name, such as an approval method.
	Method string
	// Payload is the native request parameters.
	Payload json.RawMessage
	// Kind is how the chat presents an EventInteractionRequested's request,
	// such as InteractionApproval; empty means InteractionProviderRequest.
	Kind InteractionKind
	// Status is how an EventInteractionResolved's request ended, such as
	// "approved", "denied", or "timed_out"; empty means "resolved".
	Status string
	// Answers is what the user answered, recorded with an
	// EventInteractionResolved, without the answers the request marked
	// secret.
	Answers json.RawMessage
}

// InteractionKind names how the chat presents an Interaction, such as
// InteractionApproval.
type InteractionKind string

// Validate returns ErrInvalidEvent when e lacks a field its Kind needs, or
// has an unknown Kind.
func (e Event) Validate() error {
	var missing string
	switch e.Kind {
	case EventContent:
		if e.Content == nil {
			missing = "Content"
		}
	case EventSessionIdentified:
		if e.SessionID == "" {
			missing = "SessionID"
		}
	case EventJobStarted, EventJobFinished:
		if e.JobID == "" {
			missing = "JobID"
		}
	case EventInteractionRequested, EventInteractionResolved:
		if e.Interaction == nil || e.Interaction.ID == "" {
			missing = "Interaction.ID"
		}
	case EventFailed:
		if e.Err == nil && e.Message == "" {
			missing = "Err or Message"
		}
	case EventTurnStarted, EventTurnCompleted:
	default:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidEvent, e.Kind)
	}
	if e.Origin != "" && e.Origin != OriginUser && e.Origin != OriginAgent {
		return fmt.Errorf("%w: unknown origin %q", ErrInvalidEvent, e.Origin)
	}
	if missing != "" {
		return fmt.Errorf("%w: %s needs %s", ErrInvalidEvent, e.Kind, missing)
	}
	return nil
}

// failure returns the error of an EventFailed: its typed Err, with Message
// when both are set, or service.ErrRunFailed with Message.
func (e Event) failure() error {
	switch {
	case e.Err != nil && e.Message != "":
		return fmt.Errorf("%w: %s", e.Err, e.Message)
	case e.Err != nil:
		return e.Err
	default:
		return fmt.Errorf("%w: %s", service.ErrRunFailed, e.Message)
	}
}
