package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// Live is a chat's live connection: it follows the chat's events as they are
// stored, with its run's transient messages, and passes prompts, cancels, and
// answers to the agent's questions to the chat's run. The run module does the
// work; the wiring adapts its hub and service to LiveRuns.
type Live struct {
	runs LiveRuns
}

// LiveRuns is what a live connection needs from the run module.
type LiveRuns interface {
	// Follow replays the chat's events after afterSeq, then a sync message,
	// then streams new events until the Feed is closed.
	Follow(ctx context.Context, id chat.ID, afterSeq int64) (Feed, error)
	// Start starts a run of the prompt, sending its transient messages to
	// transient.
	Start(input PromptInput, transient func(chat.Event)) error
	// CancelPrompt asks the chat's run to stop and reports whether one was
	// running.
	CancelPrompt(ctx context.Context, id chat.ID) bool
	// RespondInteraction hands an answer to the chat's run.
	RespondInteraction(id chat.ID, response harnessservice.InteractionResponse) error
}

// Feed is one connection's stream of a chat's events.
type Feed interface {
	Events() <-chan chat.Event
	SendTransient(chat.Event)
	Close()
}

// PromptInput is a prompt sent over a live connection by Email, with
// IsAdmin from the session, never from the client.
type PromptInput struct {
	ChatID chat.ID
	Prompt string
	// TimeZone is the sender's IANA timezone, as their browser reported it.
	// Empty when it is unknown.
	TimeZone string
	Email    string
	IsAdmin  bool
	// ParentContext is the context the run starts from: rooted in
	// Background, with the audit caller of the request that opened the
	// connection.
	ParentContext context.Context
}

// NewLive returns live connections over runs.
func NewLive(runs LiveRuns) *Live {
	return &Live{runs: runs}
}

// Follow opens the chat's event stream after afterSeq.
func (l *Live) Follow(ctx context.Context, id chat.ID, afterSeq int64) (Feed, error) {
	return l.runs.Follow(ctx, id, afterSeq)
}

// Prompt starts a run of input, sending its transient messages to transient.
func (l *Live) Prompt(input PromptInput, transient func(chat.Event)) error {
	return l.runs.Start(input, transient)
}

// Cancel asks the chat's run to stop and reports whether one was running.
func (l *Live) Cancel(ctx context.Context, id chat.ID) bool {
	return l.runs.CancelPrompt(ctx, id)
}

// Respond hands the browser's answer to the agent's question interactionID
// to the chat's run.
func (l *Live) Respond(id chat.ID, interactionID string, result, failure json.RawMessage) error {
	return l.runs.RespondInteraction(id, harnessservice.InteractionResponse{
		ID: interactionID, Result: result, Error: failure,
	})
}

// PromptAckEvent tells the sending browser what happened to its prompt, so
// a queued message is only dropped there once a run has accepted it. It is
// transient: never stored or sent to other connections.
func PromptAckEvent(clientID string, accepted bool) chat.Event {
	subtype := "prompt_rejected"
	if accepted {
		subtype = "prompt_accepted"
	}
	data, _ := json.Marshal(map[string]string{"clientId": clientID})
	return chat.Event{
		T:       time.Now().UnixMilli(),
		Type:    "system",
		Subtype: subtype,
		Data:    data,
	}
}

// ErrorEvent is the transient error message a live connection sends: a run
// that could not be cancelled or an answer that could not be delivered.
func ErrorEvent(message string) chat.Event {
	return chat.Event{T: time.Now().UnixMilli(), Type: "error", Message: message}
}
