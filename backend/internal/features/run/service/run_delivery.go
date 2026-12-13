package service

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// runDelivery separates protocol acceptance from UI completion. A completed
// text stream without acceptance evidence cannot make a native session resumable.
type runDelivery struct {
	store            chatservice.ConversationRuntime
	run              chat.RunReference
	nativeID         string
	nativeCheckpoint string
	contextTokens    int64
	completed        bool
	failed           bool
	interrupted      bool
	acceptanceErr    error
	accepted         bool
	inputObserved    bool
}

// observe records acceptance, the native session, and how the run ended.
func (d *runDelivery) observe(ctx context.Context, event harnessservice.Event) {
	if event.SessionID != "" {
		d.nativeID = event.SessionID
	}
	switch event.Type {
	case harnessservice.EventInputAccepted:
		d.inputObserved = true
		if d.accepted || d.acceptanceErr != nil {
			return
		}
		evidence := chat.InputAcceptance{NativeSessionID: d.nativeID, Evidence: event.Status}
		d.acceptanceErr = d.store.AcceptRunInput(ctx, d.run, evidence)
		d.accepted = d.acceptanceErr == nil
	case harnessservice.EventRunCompleted:
		d.completed = true
		d.contextTokens = event.ContextTokens
		d.nativeCheckpoint = event.NativeCheckpoint
	case harnessservice.EventRunFailed:
		d.failed = true
	case harnessservice.EventRunInterrupted:
		d.interrupted = true
	}
}

// finish records the run's outcome on its native session and returns the
// run's error joined with any acceptance or recording error.
func (d *runDelivery) finish(ctx context.Context, cancellation, errorFromRun error) error {
	err := errors.Join(errorFromRun, d.acceptanceErr)
	// Recovery errors are replay-safe only before input reached the harness.
	// Never retry a provider that reports one after accepting the current turn.
	if d.inputObserved && (errors.Is(err, harnessservice.ErrSessionNotFound) || errors.Is(err, harnessservice.ErrNativeCheckpointUnavailable)) {
		err = errors.New(err.Error())
	}
	status := "uncertain"
	switch {
	case cancellation != nil || d.interrupted:
		status = "interrupted"
	case !d.inputObserved && (errors.Is(err, harness.ErrUnverifiedSession) || errors.Is(err, harnessservice.ErrSessionNotFound) || errors.Is(err, harnessservice.ErrNativeCheckpointUnavailable)):
		status = "unverified"
	case err != nil || d.failed:
		status = "failed"
	case d.completed:
		status = "completed"
	}
	outcome := chat.RunOutcome{Status: status, ContextTokens: d.contextTokens, NativeSessionID: d.nativeID, NativeCheckpoint: d.nativeCheckpoint}
	return errors.Join(err, d.store.FinishRun(ctx, d.run, outcome))
}
