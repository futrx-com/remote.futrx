package adapter

import (
	"fmt"
	"maps"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Lifecycle is the platform's record of one harness process: its native
// session, the turn in progress, the background jobs and interactions still
// open, and how the process ended. A process may run several turns: one per
// user input, plus agent turns a finished background job starts.
//
// The platform drives it from one loop, so it is not safe for concurrent
// use: Allow before handing input to the Protocol, Sent once the write
// succeeded, Observe for every decoded event, and Exited once when the
// process ends. The Transitions tell the platform when to start or stop
// timers, and Settled when a two-way session has nothing left to do.
type Lifecycle struct {
	features     TurnFeatures
	state        State
	sessionID    string
	current      *openTurn
	awaitingTurn bool
	interrupting bool
	jobs         map[string]struct{}
	interactions map[string]struct{}
	started      bool
	completed    int
	last         TurnSummary
	failure      error
	outcome      *Outcome
}

// State is where a process is in its lifecycle, such as StateTurn.
type State string

// Transition is the state change one event caused. From equals To when the
// state did not change.
type Transition struct {
	From State
	To   State
}

// TurnSummary is what the Lifecycle keeps from the last completed turn.
type TurnSummary struct {
	ID          string
	Origin      TurnOrigin
	Interrupted bool
	Usage       *service.Usage
	Checkpoint  string
	// ContextTokens is the size of the turn's last inference.
	ContextTokens int64
}

// Outcome is how a process ended.
type Outcome struct {
	Result Result
	// Err says why a ResultFailed run failed.
	Err error
	// Started reports whether a turn began, so the CLI took the input.
	Started bool
	// Turns counts the completed turns, user and agent.
	Turns     int
	SessionID string
	Last      TurnSummary
	// AbandonedJobs are background jobs still running when the process
	// exited; they ended with it.
	AbandonedJobs []string
}

// Result names how a process ended, such as ResultInterrupted.
type Result string

// openTurn is the turn in progress. Its id stays empty until the CLI names
// it.
type openTurn struct {
	id     string
	origin TurnOrigin
}

// NewLifecycle returns the Lifecycle of a process just started for a harness
// whose manifest claims turns.
func NewLifecycle(turns TurnFeatures) *Lifecycle {
	return &Lifecycle{
		features:     turns,
		state:        StateStarting,
		jobs:         map[string]struct{}{},
		interactions: map[string]struct{}{},
	}
}

// State returns where the process is now.
func (l *Lifecycle) State() State {
	return l.state
}

// SessionID returns the native session the process reported, or empty.
func (l *Lifecycle) SessionID() string {
	return l.sessionID
}

// OpenJobs returns the background jobs still running, sorted.
func (l *Lifecycle) OpenJobs() []string {
	return slices.Sorted(maps.Keys(l.jobs))
}

// PendingInteractions returns the interactions waiting for an answer, sorted.
func (l *Lifecycle) PendingInteractions() []string {
	return slices.Sorted(maps.Keys(l.interactions))
}

// Settled reports whether the process has nothing left to do: a turn
// completed, no turn or background job runs, no interaction waits, and no
// input is on its way. A two-way session can then be closed.
func (l *Lifecycle) Settled() bool {
	return l.state == StateIdle && !l.awaitingTurn && len(l.interactions) == 0
}

// Allow returns why input may not be sent now, or nil: ErrSessionClosed after
// exit, ErrTurnInProgress for a second user turn, ErrInputUnsupported for
// steering the manifest does not claim or an unknown kind, ErrNoActiveTurn
// for steering or interrupting with no turn, and ErrUnknownInteraction for an
// answer to no pending request. It changes nothing.
func (l *Lifecycle) Allow(input Input) error {
	if l.state == StateExited {
		return ErrSessionClosed
	}
	busy := l.current != nil || l.awaitingTurn
	switch input.Kind {
	case InputTurn:
		if busy {
			return ErrTurnInProgress
		}
	case InputSteer:
		if !l.features.Steering {
			return fmt.Errorf("%w: steering", ErrInputUnsupported)
		}
		if l.current == nil {
			return ErrNoActiveTurn
		}
	case InputAnswer:
		if _, ok := l.interactions[input.Answer.ID]; !ok {
			return fmt.Errorf("%w: %q", ErrUnknownInteraction, input.Answer.ID)
		}
	case InputInterrupt:
		if !busy {
			return ErrNoActiveTurn
		}
	default:
		return fmt.Errorf("%w: %q", ErrInputUnsupported, input.Kind)
	}
	return nil
}

// Sent records input once it was written: a user turn is now on its way, an
// answered interaction no longer waits, and an interrupt marks the turn in
// progress as interrupted. Call it for the first prompt too, even when it
// travels in the launch arguments. It returns Allow's error and records
// nothing when input is not allowed.
func (l *Lifecycle) Sent(input Input) error {
	if err := l.Allow(input); err != nil {
		return err
	}
	switch input.Kind {
	case InputTurn:
		l.awaitingTurn = true
	case InputAnswer:
		delete(l.interactions, input.Answer.ID)
	case InputInterrupt:
		l.interrupting = true
	}
	return nil
}

// Observe applies one decoded event and returns the state change it caused.
// Content that shows the agent working (accepted input, text, reasoning,
// tools) opens a turn
// when none is in progress, so a CLI need not report turn starts; such a
// turn answers the input on its way, or else is an agent turn. It returns
// ErrSessionClosed after exit, ErrInvalidEvent for a malformed event, and
// ErrUnexpectedEvent for one that contradicts the turn in progress or
// reports a feature the manifest does not claim; the state is then
// unchanged.
func (l *Lifecycle) Observe(event Event) (Transition, error) {
	from := l.state
	unchanged := Transition{From: from, To: from}
	if l.state == StateExited {
		return unchanged, ErrSessionClosed
	}
	if err := event.Validate(); err != nil {
		return unchanged, err
	}
	if err := l.check(event); err != nil {
		return unchanged, err
	}
	switch event.Kind {
	case EventSessionIdentified:
		l.sessionID = event.SessionID
	case EventTurnStarted:
		l.begin(event.TurnID, event.Origin)
	case EventContent:
		if !event.Background && opensTurn(event.Content) {
			l.begin("", "")
		}
	case EventInteractionRequested:
		l.begin("", "")
		l.interactions[event.Interaction.ID] = struct{}{}
	case EventInteractionResolved:
		delete(l.interactions, event.Interaction.ID)
	case EventJobStarted:
		l.jobs[event.JobID] = struct{}{}
	case EventJobFinished:
		delete(l.jobs, event.JobID)
	case EventTurnCompleted:
		// A CLI that only reports results completes a turn it never started.
		l.begin(event.TurnID, event.Origin)
		l.finish(event)
	case EventFailed:
		l.fail(event.failure())
	}
	l.state = l.resting()
	return Transition{From: from, To: l.state}, nil
}

// Exited records that the process ended with err, the platform's wait error,
// and returns how the run ended. A recorded failure decides the outcome. A
// turn still in progress, or input never answered, fails with
// ErrTurnIncomplete unless it was being interrupted. Jobs still open died
// with the process and are listed in AbandonedJobs. Later calls return the
// same Outcome.
func (l *Lifecycle) Exited(err error) Outcome {
	if l.outcome != nil {
		return *l.outcome
	}
	outcome := Outcome{
		Result:        ResultCompleted,
		Started:       l.started,
		Turns:         l.completed,
		SessionID:     l.sessionID,
		Last:          l.last,
		AbandonedJobs: l.OpenJobs(),
	}
	inProgress := l.current != nil || l.awaitingTurn
	switch {
	case l.failure != nil:
		outcome.Result, outcome.Err = ResultFailed, l.failure
	case inProgress && l.interrupting:
		outcome.Result = ResultInterrupted
	case inProgress && err != nil:
		outcome.Result, outcome.Err = ResultFailed, fmt.Errorf("%w: %w", ErrTurnIncomplete, err)
	case inProgress:
		outcome.Result, outcome.Err = ResultFailed, ErrTurnIncomplete
	case l.last.Interrupted:
		outcome.Result = ResultInterrupted
	case err != nil:
		outcome.Result, outcome.Err = ResultFailed, err
	}
	l.state = StateExited
	l.current, l.awaitingTurn, l.interrupting = nil, false, false
	clear(l.jobs)
	clear(l.interactions)
	l.outcome = &outcome
	return outcome
}

// check returns ErrUnexpectedEvent when event reports a feature the manifest
// does not claim, or names a turn other than the one in progress.
func (l *Lifecycle) check(event Event) error {
	switch event.Kind {
	case EventJobStarted, EventJobFinished:
		if !l.features.BackgroundJobs {
			return fmt.Errorf("%w: %s without Turns.BackgroundJobs", ErrUnexpectedEvent, event.Kind)
		}
	case EventInteractionRequested, EventInteractionResolved:
		if !l.features.Interactions {
			return fmt.Errorf("%w: %s without Turns.Interactions", ErrUnexpectedEvent, event.Kind)
		}
	case EventTurnStarted, EventTurnCompleted:
		if l.current != nil && l.current.id != "" && event.TurnID != "" && event.TurnID != l.current.id {
			return fmt.Errorf("%w: %s for turn %q while turn %q is in progress", ErrUnexpectedEvent, event.Kind, event.TurnID, l.current.id)
		}
	}
	return nil
}

// begin opens a turn unless one is in progress, which then takes id if it
// had none. Without an origin, the turn answers the user input on its way,
// or the first prompt, and is otherwise an agent turn. A user turn clears an
// earlier failure: the user chose to go on.
func (l *Lifecycle) begin(id string, origin TurnOrigin) {
	if l.current != nil {
		if l.current.id == "" {
			l.current.id = id
		}
		return
	}
	if origin == "" {
		origin = OriginAgent
		if l.awaitingTurn || (l.completed == 0 && l.failure == nil) {
			origin = OriginUser
		}
	}
	if origin == OriginUser {
		l.awaitingTurn = false
		l.failure = nil
	}
	l.current = &openTurn{id: id, origin: origin}
	l.started = true
}

// finish closes the turn in progress with event's usage and checkpoint. The
// turn's unanswered interactions close with it.
func (l *Lifecycle) finish(event Event) {
	l.last = TurnSummary{
		ID:            l.current.id,
		Origin:        l.current.origin,
		Interrupted:   event.Interrupted || l.interrupting,
		Usage:         event.Usage,
		Checkpoint:    event.Checkpoint,
		ContextTokens: event.ContextTokens,
	}
	l.completed++
	l.current, l.interrupting = nil, false
	clear(l.interactions)
}

// fail records err and drops the turn in progress, the input on its way, and
// the interactions waiting: none of them will complete.
func (l *Lifecycle) fail(err error) {
	l.failure = err
	l.current, l.awaitingTurn, l.interrupting = nil, false, false
	clear(l.interactions)
}

// resting returns the state that follows from what is open: a turn, then
// background jobs, then nothing yet, then idle.
func (l *Lifecycle) resting() State {
	switch {
	case l.current != nil:
		return StateTurn
	case len(l.jobs) > 0:
		return StateBackground
	case l.completed == 0 && l.failure == nil:
		return StateStarting
	default:
		return StateIdle
	}
}

// opensTurn reports whether content shows the agent working: the CLI
// accepting the input, assistant text, reasoning, or a tool. Usage, quota,
// and system notices can arrive between turns and open none.
func opensTurn(content *service.Event) bool {
	switch content.Type {
	case service.EventInputAccepted, service.EventAssistantTextDelta, service.EventReasoningDelta,
		service.EventToolStarted, service.EventToolCompleted:
		return true
	default:
		return false
	}
}
