package tests

import (
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// adapterAllFeatures claims every lifecycle feature.
func adapterAllFeatures() adapter.TurnFeatures {
	return adapter.TurnFeatures{Steering: true, BackgroundJobs: true, Interactions: true}
}

// adapterText is an assistant text delta.
func adapterText(value string) adapter.Event {
	return adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: value}}
}

// adapterMustSend records a turn or other input and fails the test when refused.
func adapterMustSend(t *testing.T, lifecycle *adapter.Lifecycle, input adapter.Input) {
	t.Helper()
	if err := lifecycle.Sent(input); err != nil {
		t.Fatalf("Sent(%s) = %v", input.Kind, err)
	}
}

// adapterObserve applies events and returns the state after each one.
func adapterObserve(t *testing.T, lifecycle *adapter.Lifecycle, events ...adapter.Event) []adapter.State {
	t.Helper()
	states := make([]adapter.State, 0, len(events))
	for _, event := range events {
		transition, err := lifecycle.Observe(event)
		if err != nil {
			t.Fatalf("Observe(%s) = %v", event.Kind, err)
		}
		states = append(states, transition.To)
	}
	return states
}

// TestAdapterLifecycleOneShotTurn checks print mode: one prompt, content, a result,
// and a clean exit.
func TestAdapterLifecycleOneShotTurn(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn, Message: adapter.TextMessage("hi")})
	states := adapterObserve(t, lifecycle,
		adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: "s1"},
		adapterText("hello"),
		adapter.Event{Kind: adapter.EventTurnCompleted, Usage: &service.Usage{OutputTokens: 3}},
	)
	if want := []adapter.State{adapter.StateStarting, adapter.StateTurn, adapter.StateIdle}; !slices.Equal(states, want) {
		t.Fatalf("states = %v, want %v", states, want)
	}
	if !lifecycle.Settled() {
		t.Fatal("Settled() = false after the only turn completed")
	}
	outcome := lifecycle.Exited(nil)
	if outcome.Result != adapter.ResultCompleted || !outcome.Started || outcome.Turns != 1 || outcome.SessionID != "s1" ||
		outcome.Last.Origin != adapter.OriginUser || outcome.Last.Usage.OutputTokens != 3 {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// TestAdapterLifecycleBackgroundJobStartsAgentTurn checks a turn that leaves a job
// running, the job finishing, and the agent turn it starts.
func TestAdapterLifecycleBackgroundJobStartsAgentTurn(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapterAllFeatures())
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn})
	states := adapterObserve(t, lifecycle,
		adapterText("starting the build"),
		adapter.Event{Kind: adapter.EventJobStarted, JobID: "build"},
		adapter.Event{Kind: adapter.EventTurnCompleted},
	)
	if states[len(states)-1] != adapter.StateBackground || lifecycle.Settled() {
		t.Fatalf("after the first turn: state %s, settled %v; want background, not settled", lifecycle.State(), lifecycle.Settled())
	}
	if err := lifecycle.Allow(adapter.Input{Kind: adapter.InputSteer}); !errors.Is(err, adapter.ErrNoActiveTurn) {
		t.Fatalf("Allow(steer) between turns = %v, want ErrNoActiveTurn", err)
	}
	states = adapterObserve(t, lifecycle,
		adapter.Event{Kind: adapter.EventJobFinished, JobID: "build"},
		adapterText("the build passed"),
		adapter.Event{Kind: adapter.EventTurnCompleted, Checkpoint: "c2"},
	)
	if want := []adapter.State{adapter.StateIdle, adapter.StateTurn, adapter.StateIdle}; !slices.Equal(states, want) {
		t.Fatalf("states = %v, want %v", states, want)
	}
	outcome := lifecycle.Exited(nil)
	if outcome.Result != adapter.ResultCompleted || outcome.Turns != 2 || outcome.Last.Origin != adapter.OriginAgent || outcome.Last.Checkpoint != "c2" {
		t.Fatalf("outcome = %+v", outcome)
	}
}

// TestAdapterLifecycleAmbientContentOpensNoTurn checks that usage arriving after a
// result does not start a turn the process never completes.
func TestAdapterLifecycleAmbientContentOpensNoTurn(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, lifecycle,
		adapterText("done"),
		adapter.Event{Kind: adapter.EventTurnCompleted},
		adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventUsageUpdated}},
	)
	if outcome := lifecycle.Exited(nil); outcome.Result != adapter.ResultCompleted {
		t.Fatalf("outcome = %+v, want completed", outcome)
	}
}

// TestAdapterLifecycleExitAbandonsJobs checks that jobs still running at exit are
// reported.
func TestAdapterLifecycleExitAbandonsJobs(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapterAllFeatures())
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, lifecycle,
		adapter.Event{Kind: adapter.EventJobStarted, JobID: "server"},
		adapter.Event{Kind: adapter.EventJobStarted, JobID: "watch"},
		adapter.Event{Kind: adapter.EventTurnCompleted},
	)
	outcome := lifecycle.Exited(nil)
	if outcome.Result != adapter.ResultCompleted || !slices.Equal(outcome.AbandonedJobs, []string{"server", "watch"}) {
		t.Fatalf("outcome = %+v", outcome)
	}
	if lifecycle.State() != adapter.StateExited || len(lifecycle.OpenJobs()) != 0 {
		t.Fatalf("after exit: state %s, jobs %v", lifecycle.State(), lifecycle.OpenJobs())
	}
}

// TestAdapterLifecycleInterrupt checks a protocol interrupt the CLI confirms and a
// signal that kills the process mid-turn.
func TestAdapterLifecycleInterrupt(t *testing.T) {
	confirmed := adapter.NewLifecycle(adapterAllFeatures())
	adapterMustSend(t, confirmed, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, confirmed, adapterText("working"))
	adapterMustSend(t, confirmed, adapter.Input{Kind: adapter.InputInterrupt})
	adapterObserve(t, confirmed, adapter.Event{Kind: adapter.EventTurnCompleted, Interrupted: true})
	if outcome := confirmed.Exited(errors.New("exit status 130")); outcome.Result != adapter.ResultInterrupted || outcome.Err != nil {
		t.Fatalf("confirmed interrupt outcome = %+v", outcome)
	}

	signalled := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, signalled, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, signalled, adapterText("working"))
	adapterMustSend(t, signalled, adapter.Input{Kind: adapter.InputInterrupt})
	if outcome := signalled.Exited(errors.New("signal: interrupt")); outcome.Result != adapter.ResultInterrupted {
		t.Fatalf("signalled interrupt outcome = %+v", outcome)
	}
}

// TestAdapterLifecycleExitMidTurnFails checks that a process dying during a turn,
// or before answering its prompt, fails with ErrTurnIncomplete.
func TestAdapterLifecycleExitMidTurnFails(t *testing.T) {
	crashed := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, crashed, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, crashed, adapterText("half"))
	exitErr := errors.New("exit status 1")
	outcome := crashed.Exited(exitErr)
	if outcome.Result != adapter.ResultFailed || !errors.Is(outcome.Err, adapter.ErrTurnIncomplete) || !errors.Is(outcome.Err, exitErr) {
		t.Fatalf("outcome = %+v, want ErrTurnIncomplete wrapping the exit error", outcome)
	}

	silent := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, silent, adapter.Input{Kind: adapter.InputTurn})
	if outcome := silent.Exited(nil); !errors.Is(outcome.Err, adapter.ErrTurnIncomplete) || outcome.Started {
		t.Fatalf("silent exit outcome = %+v, want ErrTurnIncomplete and not started", outcome)
	}
}

// TestAdapterLifecycleStartedOnAcceptedInput checks that the CLI accepting the
// input starts the turn, and that a refusal before that leaves it unstarted,
// so a missing session can be told apart from a failed turn.
func TestAdapterLifecycleStartedOnAcceptedInput(t *testing.T) {
	refused := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, refused, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, refused, adapter.Event{Kind: adapter.EventFailed, Err: service.ErrSessionNotFound})
	if outcome := refused.Exited(nil); outcome.Started || !errors.Is(outcome.Err, service.ErrSessionNotFound) {
		t.Fatalf("refused outcome = %+v, want not started", outcome)
	}

	accepted := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, accepted, adapter.Input{Kind: adapter.InputTurn})
	states := adapterObserve(t, accepted,
		adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventInputAccepted}},
		adapter.Event{Kind: adapter.EventFailed, Message: "model overloaded"},
	)
	if states[0] != adapter.StateTurn {
		t.Fatalf("state after accepted input = %s, want turn", states[0])
	}
	if outcome := accepted.Exited(nil); !outcome.Started || outcome.Result != adapter.ResultFailed {
		t.Fatalf("accepted outcome = %+v, want started and failed", outcome)
	}
}

// TestAdapterLifecycleFailureIsTyped checks that EventFailed's typed error decides
// the outcome, and that a later user turn clears it.
func TestAdapterLifecycleFailureIsTyped(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, lifecycle, adapterText("reading"), adapter.Event{Kind: adapter.EventFailed, Err: service.ErrContextLimit, Message: "prompt too long"})
	if lifecycle.State() != adapter.StateIdle {
		t.Fatalf("state after failure = %s, want idle", lifecycle.State())
	}
	if outcome := lifecycle.Exited(nil); outcome.Result != adapter.ResultFailed || !errors.Is(outcome.Err, service.ErrContextLimit) {
		t.Fatalf("outcome = %+v, want ErrContextLimit", outcome)
	}

	recovered := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, recovered, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, recovered, adapter.Event{Kind: adapter.EventFailed, Message: "overloaded"})
	adapterMustSend(t, recovered, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, recovered, adapterText("ok"), adapter.Event{Kind: adapter.EventTurnCompleted})
	if outcome := recovered.Exited(nil); outcome.Result != adapter.ResultCompleted {
		t.Fatalf("outcome after a new turn = %+v, want completed", outcome)
	}
}

// TestAdapterLifecycleInputRules checks what input is refused, and when.
func TestAdapterLifecycleInputRules(t *testing.T) {
	plain := adapter.NewLifecycle(adapter.TurnFeatures{})
	adapterMustSend(t, plain, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, plain, adapterText("working"))
	for input, want := range map[adapter.InputKind]error{
		adapter.InputTurn:  adapter.ErrTurnInProgress,
		adapter.InputSteer: adapter.ErrInputUnsupported,
		"reboot":           adapter.ErrInputUnsupported,
	} {
		if err := plain.Allow(adapter.Input{Kind: input}); !errors.Is(err, want) {
			t.Errorf("Allow(%s) = %v, want %v", input, err, want)
		}
	}
	if err := adapter.NewLifecycle(adapter.TurnFeatures{}).Allow(adapter.Input{Kind: adapter.InputInterrupt}); !errors.Is(err, adapter.ErrNoActiveTurn) {
		t.Errorf("Allow(interrupt) before any turn = %v, want ErrNoActiveTurn", err)
	}

	steerable := adapter.NewLifecycle(adapterAllFeatures())
	adapterMustSend(t, steerable, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, steerable, adapterText("working"))
	adapterMustSend(t, steerable, adapter.Input{Kind: adapter.InputSteer, Message: adapter.TextMessage("also run the tests")})

	plain.Exited(nil)
	if err := plain.Allow(adapter.Input{Kind: adapter.InputTurn}); !errors.Is(err, adapter.ErrSessionClosed) {
		t.Errorf("Allow after exit = %v, want ErrSessionClosed", err)
	}
	if _, err := plain.Observe(adapterText("late")); !errors.Is(err, adapter.ErrSessionClosed) {
		t.Errorf("Observe after exit = %v, want ErrSessionClosed", err)
	}
}

// TestAdapterLifecycleInteractions checks that a pending approval keeps the process
// unsettled until it is answered.
func TestAdapterLifecycleInteractions(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapterAllFeatures())
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputTurn})
	adapterObserve(t, lifecycle, adapter.Event{Kind: adapter.EventInteractionRequested, Interaction: &adapter.Interaction{ID: "7", Method: "approval"}})
	if lifecycle.State() != adapter.StateTurn || !slices.Equal(lifecycle.PendingInteractions(), []string{"7"}) {
		t.Fatalf("state %s, pending %v", lifecycle.State(), lifecycle.PendingInteractions())
	}
	if err := lifecycle.Allow(adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: "8"}}); !errors.Is(err, adapter.ErrUnknownInteraction) {
		t.Fatalf("Allow(answer 8) = %v, want ErrUnknownInteraction", err)
	}
	adapterMustSend(t, lifecycle, adapter.Input{Kind: adapter.InputAnswer, Answer: service.InteractionResponse{ID: "7"}})
	adapterObserve(t, lifecycle, adapter.Event{Kind: adapter.EventTurnCompleted})
	if !lifecycle.Settled() {
		t.Fatal("Settled() = false after the approval was answered and the turn completed")
	}
}

// TestAdapterLifecycleRejectsContradictions checks malformed events, undeclared
// features, and a turn ID that does not match the turn in progress.
func TestAdapterLifecycleRejectsContradictions(t *testing.T) {
	lifecycle := adapter.NewLifecycle(adapter.TurnFeatures{})
	for event, want := range map[*adapter.Event]error{
		{Kind: "mystery"}:                                 adapter.ErrInvalidEvent,
		{Kind: adapter.EventContent}:                      adapter.ErrInvalidEvent,
		{Kind: adapter.EventSessionIdentified}:            adapter.ErrInvalidEvent,
		{Kind: adapter.EventTurnStarted, Origin: "robot"}: adapter.ErrInvalidEvent,
		{Kind: adapter.EventJobStarted, JobID: "j"}:       adapter.ErrUnexpectedEvent,
		{Kind: adapter.EventInteractionRequested, Interaction: &adapter.Interaction{ID: "1"}}: adapter.ErrUnexpectedEvent,
	} {
		if _, err := lifecycle.Observe(*event); !errors.Is(err, want) {
			t.Errorf("Observe(%+v) = %v, want %v", *event, err, want)
		}
	}
	adapterObserve(t, lifecycle, adapter.Event{Kind: adapter.EventTurnStarted, TurnID: "t1"})
	transition, err := lifecycle.Observe(adapter.Event{Kind: adapter.EventTurnCompleted, TurnID: "t2"})
	if !errors.Is(err, adapter.ErrUnexpectedEvent) || transition.From != adapter.StateTurn || transition.To != adapter.StateTurn {
		t.Fatalf("Observe(completed t2) = %+v, %v; want unchanged and ErrUnexpectedEvent", transition, err)
	}
}
