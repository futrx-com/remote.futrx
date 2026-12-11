package adapter

import (
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// allFeatures claims every lifecycle feature.
func allFeatures() TurnFeatures {
	return TurnFeatures{Steering: true, BackgroundJobs: true, Interactions: true}
}

// text is an assistant text delta.
func text(value string) Event {
	return Event{Kind: EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: value}}
}

// mustSend records a turn or other input and fails the test when refused.
func mustSend(t *testing.T, lifecycle *Lifecycle, input Input) {
	t.Helper()
	if err := lifecycle.Sent(input); err != nil {
		t.Fatalf("Sent(%s) = %v", input.Kind, err)
	}
}

// observe applies events and returns the state after each one.
func observe(t *testing.T, lifecycle *Lifecycle, events ...Event) []State {
	t.Helper()
	states := make([]State, 0, len(events))
	for _, event := range events {
		transition, err := lifecycle.Observe(event)
		if err != nil {
			t.Fatalf("Observe(%s) = %v", event.Kind, err)
		}
		states = append(states, transition.To)
	}
	return states
}

// TestLifecycleOneShotTurn checks print mode: one prompt, content, a result,
// and a clean exit.
func TestLifecycleOneShotTurn(t *testing.T) {
	lifecycle := NewLifecycle(TurnFeatures{})
	mustSend(t, lifecycle, Input{Kind: InputTurn, Message: TextMessage("hi")})
	states := observe(t, lifecycle,
		Event{Kind: EventSessionIdentified, SessionID: "s1"},
		text("hello"),
		Event{Kind: EventTurnCompleted, Usage: &service.Usage{OutputTokens: 3}},
	)
	if want := []State{StateStarting, StateTurn, StateIdle}; !slices.Equal(states, want) {
		t.Fatalf("states = %v, want %v", states, want)
	}
	if !lifecycle.Settled() {
		t.Fatal("Settled() = false after the only turn completed")
	}
	outcome := lifecycle.Exited(nil)
	if outcome.Result != ResultCompleted || !outcome.Started || outcome.Turns != 1 || outcome.SessionID != "s1" ||
		outcome.Last.Origin != OriginUser || outcome.Last.Usage.OutputTokens != 3 {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// TestLifecycleBackgroundJobStartsAgentTurn checks a turn that leaves a job
// running, the job finishing, and the agent turn it starts.
func TestLifecycleBackgroundJobStartsAgentTurn(t *testing.T) {
	lifecycle := NewLifecycle(allFeatures())
	mustSend(t, lifecycle, Input{Kind: InputTurn})
	states := observe(t, lifecycle,
		text("starting the build"),
		Event{Kind: EventJobStarted, JobID: "build"},
		Event{Kind: EventTurnCompleted},
	)
	if states[len(states)-1] != StateBackground || lifecycle.Settled() {
		t.Fatalf("after the first turn: state %s, settled %v; want background, not settled", lifecycle.State(), lifecycle.Settled())
	}
	if err := lifecycle.Allow(Input{Kind: InputSteer}); !errors.Is(err, ErrNoActiveTurn) {
		t.Fatalf("Allow(steer) between turns = %v, want ErrNoActiveTurn", err)
	}
	states = observe(t, lifecycle,
		Event{Kind: EventJobFinished, JobID: "build"},
		text("the build passed"),
		Event{Kind: EventTurnCompleted, Checkpoint: "c2"},
	)
	if want := []State{StateIdle, StateTurn, StateIdle}; !slices.Equal(states, want) {
		t.Fatalf("states = %v, want %v", states, want)
	}
	outcome := lifecycle.Exited(nil)
	if outcome.Result != ResultCompleted || outcome.Turns != 2 || outcome.Last.Origin != OriginAgent || outcome.Last.Checkpoint != "c2" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// TestLifecycleAmbientContentOpensNoTurn checks that usage arriving after a
// result does not start a turn the process never completes.
func TestLifecycleAmbientContentOpensNoTurn(t *testing.T) {
	lifecycle := NewLifecycle(TurnFeatures{})
	mustSend(t, lifecycle, Input{Kind: InputTurn})
	observe(t, lifecycle,
		text("done"),
		Event{Kind: EventTurnCompleted},
		Event{Kind: EventContent, Content: &service.Event{Type: service.EventUsageUpdated}},
	)
	if outcome := lifecycle.Exited(nil); outcome.Result != ResultCompleted {
		t.Fatalf("outcome = %+v, want completed", outcome)
	}
}

// TestLifecycleExitAbandonsJobs checks that jobs still running at exit are
// reported.
func TestLifecycleExitAbandonsJobs(t *testing.T) {
	lifecycle := NewLifecycle(allFeatures())
	mustSend(t, lifecycle, Input{Kind: InputTurn})
	observe(t, lifecycle,
		Event{Kind: EventJobStarted, JobID: "server"},
		Event{Kind: EventJobStarted, JobID: "watch"},
		Event{Kind: EventTurnCompleted},
	)
	outcome := lifecycle.Exited(nil)
	if outcome.Result != ResultCompleted || !slices.Equal(outcome.AbandonedJobs, []string{"server", "watch"}) {
		t.Fatalf("outcome = %+v", outcome)
	}
	if lifecycle.State() != StateExited || len(lifecycle.OpenJobs()) != 0 {
		t.Fatalf("after exit: state %s, jobs %v", lifecycle.State(), lifecycle.OpenJobs())
	}
}

// TestLifecycleInterrupt checks a protocol interrupt the CLI confirms and a
// signal that kills the process mid-turn.
func TestLifecycleInterrupt(t *testing.T) {
	confirmed := NewLifecycle(allFeatures())
	mustSend(t, confirmed, Input{Kind: InputTurn})
	observe(t, confirmed, text("working"))
	mustSend(t, confirmed, Input{Kind: InputInterrupt})
	observe(t, confirmed, Event{Kind: EventTurnCompleted, Interrupted: true})
	if outcome := confirmed.Exited(errors.New("exit status 130")); outcome.Result != ResultInterrupted || outcome.Err != nil {
		t.Fatalf("confirmed interrupt outcome = %+v", outcome)
	}

	signalled := NewLifecycle(TurnFeatures{})
	mustSend(t, signalled, Input{Kind: InputTurn})
	observe(t, signalled, text("working"))
	mustSend(t, signalled, Input{Kind: InputInterrupt})
	if outcome := signalled.Exited(errors.New("signal: interrupt")); outcome.Result != ResultInterrupted {
		t.Fatalf("signalled interrupt outcome = %+v", outcome)
	}
}

// TestLifecycleExitMidTurnFails checks that a process dying during a turn,
// or before answering its prompt, fails with ErrTurnIncomplete.
func TestLifecycleExitMidTurnFails(t *testing.T) {
	crashed := NewLifecycle(TurnFeatures{})
	mustSend(t, crashed, Input{Kind: InputTurn})
	observe(t, crashed, text("half"))
	exitErr := errors.New("exit status 1")
	outcome := crashed.Exited(exitErr)
	if outcome.Result != ResultFailed || !errors.Is(outcome.Err, ErrTurnIncomplete) || !errors.Is(outcome.Err, exitErr) {
		t.Fatalf("outcome = %+v, want ErrTurnIncomplete wrapping the exit error", outcome)
	}

	silent := NewLifecycle(TurnFeatures{})
	mustSend(t, silent, Input{Kind: InputTurn})
	if outcome := silent.Exited(nil); !errors.Is(outcome.Err, ErrTurnIncomplete) || outcome.Started {
		t.Fatalf("silent exit outcome = %+v, want ErrTurnIncomplete and not started", outcome)
	}
}

// TestLifecycleStartedOnAcceptedInput checks that the CLI accepting the
// input starts the turn, and that a refusal before that leaves it unstarted,
// so a missing session can be told apart from a failed turn.
func TestLifecycleStartedOnAcceptedInput(t *testing.T) {
	refused := NewLifecycle(TurnFeatures{})
	mustSend(t, refused, Input{Kind: InputTurn})
	observe(t, refused, Event{Kind: EventFailed, Err: service.ErrSessionNotFound})
	if outcome := refused.Exited(nil); outcome.Started || !errors.Is(outcome.Err, service.ErrSessionNotFound) {
		t.Fatalf("refused outcome = %+v, want not started", outcome)
	}

	accepted := NewLifecycle(TurnFeatures{})
	mustSend(t, accepted, Input{Kind: InputTurn})
	states := observe(t, accepted,
		Event{Kind: EventContent, Content: &service.Event{Type: service.EventInputAccepted}},
		Event{Kind: EventFailed, Message: "model overloaded"},
	)
	if states[0] != StateTurn {
		t.Fatalf("state after accepted input = %s, want turn", states[0])
	}
	if outcome := accepted.Exited(nil); !outcome.Started || outcome.Result != ResultFailed {
		t.Fatalf("accepted outcome = %+v, want started and failed", outcome)
	}
}

// TestLifecycleFailureIsTyped checks that EventFailed's typed error decides
// the outcome, and that a later user turn clears it.
func TestLifecycleFailureIsTyped(t *testing.T) {
	lifecycle := NewLifecycle(TurnFeatures{})
	mustSend(t, lifecycle, Input{Kind: InputTurn})
	observe(t, lifecycle, text("reading"), Event{Kind: EventFailed, Err: service.ErrContextLimit, Message: "prompt too long"})
	if lifecycle.State() != StateIdle {
		t.Fatalf("state after failure = %s, want idle", lifecycle.State())
	}
	if outcome := lifecycle.Exited(nil); outcome.Result != ResultFailed || !errors.Is(outcome.Err, service.ErrContextLimit) {
		t.Fatalf("outcome = %+v, want ErrContextLimit", outcome)
	}

	recovered := NewLifecycle(TurnFeatures{})
	mustSend(t, recovered, Input{Kind: InputTurn})
	observe(t, recovered, Event{Kind: EventFailed, Message: "overloaded"})
	mustSend(t, recovered, Input{Kind: InputTurn})
	observe(t, recovered, text("ok"), Event{Kind: EventTurnCompleted})
	if outcome := recovered.Exited(nil); outcome.Result != ResultCompleted {
		t.Fatalf("outcome after a new turn = %+v, want completed", outcome)
	}
}

// TestLifecycleInputRules checks what input is refused, and when.
func TestLifecycleInputRules(t *testing.T) {
	plain := NewLifecycle(TurnFeatures{})
	mustSend(t, plain, Input{Kind: InputTurn})
	observe(t, plain, text("working"))
	for input, want := range map[InputKind]error{
		InputTurn:  ErrTurnInProgress,
		InputSteer: ErrInputUnsupported,
		"reboot":   ErrInputUnsupported,
	} {
		if err := plain.Allow(Input{Kind: input}); !errors.Is(err, want) {
			t.Errorf("Allow(%s) = %v, want %v", input, err, want)
		}
	}
	if err := NewLifecycle(TurnFeatures{}).Allow(Input{Kind: InputInterrupt}); !errors.Is(err, ErrNoActiveTurn) {
		t.Errorf("Allow(interrupt) before any turn = %v, want ErrNoActiveTurn", err)
	}

	steerable := NewLifecycle(allFeatures())
	mustSend(t, steerable, Input{Kind: InputTurn})
	observe(t, steerable, text("working"))
	mustSend(t, steerable, Input{Kind: InputSteer, Message: TextMessage("also run the tests")})

	plain.Exited(nil)
	if err := plain.Allow(Input{Kind: InputTurn}); !errors.Is(err, ErrSessionClosed) {
		t.Errorf("Allow after exit = %v, want ErrSessionClosed", err)
	}
	if _, err := plain.Observe(text("late")); !errors.Is(err, ErrSessionClosed) {
		t.Errorf("Observe after exit = %v, want ErrSessionClosed", err)
	}
}

// TestLifecycleInteractions checks that a pending approval keeps the process
// unsettled until it is answered.
func TestLifecycleInteractions(t *testing.T) {
	lifecycle := NewLifecycle(allFeatures())
	mustSend(t, lifecycle, Input{Kind: InputTurn})
	observe(t, lifecycle, Event{Kind: EventInteractionRequested, Interaction: &Interaction{ID: "7", Method: "approval"}})
	if lifecycle.State() != StateTurn || !slices.Equal(lifecycle.PendingInteractions(), []string{"7"}) {
		t.Fatalf("state %s, pending %v", lifecycle.State(), lifecycle.PendingInteractions())
	}
	if err := lifecycle.Allow(Input{Kind: InputAnswer, Answer: service.InteractionResponse{ID: "8"}}); !errors.Is(err, ErrUnknownInteraction) {
		t.Fatalf("Allow(answer 8) = %v, want ErrUnknownInteraction", err)
	}
	mustSend(t, lifecycle, Input{Kind: InputAnswer, Answer: service.InteractionResponse{ID: "7"}})
	observe(t, lifecycle, Event{Kind: EventTurnCompleted})
	if !lifecycle.Settled() {
		t.Fatal("Settled() = false after the approval was answered and the turn completed")
	}
}

// TestLifecycleRejectsContradictions checks malformed events, undeclared
// features, and a turn ID that does not match the turn in progress.
func TestLifecycleRejectsContradictions(t *testing.T) {
	lifecycle := NewLifecycle(TurnFeatures{})
	for event, want := range map[*Event]error{
		{Kind: "mystery"}:                         ErrInvalidEvent,
		{Kind: EventContent}:                      ErrInvalidEvent,
		{Kind: EventSessionIdentified}:            ErrInvalidEvent,
		{Kind: EventTurnStarted, Origin: "robot"}: ErrInvalidEvent,
		{Kind: EventJobStarted, JobID: "j"}:       ErrUnexpectedEvent,
		{Kind: EventInteractionRequested, Interaction: &Interaction{ID: "1"}}: ErrUnexpectedEvent,
	} {
		if _, err := lifecycle.Observe(*event); !errors.Is(err, want) {
			t.Errorf("Observe(%+v) = %v, want %v", *event, err, want)
		}
	}
	observe(t, lifecycle, Event{Kind: EventTurnStarted, TurnID: "t1"})
	transition, err := lifecycle.Observe(Event{Kind: EventTurnCompleted, TurnID: "t2"})
	if !errors.Is(err, ErrUnexpectedEvent) || transition.From != StateTurn || transition.To != StateTurn {
		t.Fatalf("Observe(completed t2) = %+v, %v; want unchanged and ErrUnexpectedEvent", transition, err)
	}
}
