package service

import (
	"context"
	"errors"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Delivery observes one receiver attempt. Its state is discarded on retry.
type Delivery struct {
	isContextLimit func(harnessservice.Event) bool
	retryable      bool
	workStarted    bool
	rejected       bool
	completed      bool
}

// Observe returns true for a native capacity rejection handled internally.
func (d *Delivery) Observe(e harnessservice.Event) bool {
	if !d.retryable {
		return false
	}
	switch e.Type {
	case harnessservice.EventRunCompleted, harnessservice.EventRunInterrupted:
		d.completed = true
	case harnessservice.EventAssistantTextDelta, harnessservice.EventReasoningDelta, harnessservice.EventToolStarted, harnessservice.EventToolCompleted, harnessservice.EventInteractionRequest, harnessservice.EventCollaboration:
		d.workStarted = true
	case harnessservice.EventError, harnessservice.EventRunFailed:
		if !d.workStarted && e.Status != "retrying" && d.isContextLimit != nil && d.isContextLimit(e) {
			d.rejected = true
			return true
		}
	}
	return false
}

// Result reports a recoverable rejection only before the receiver starts work.
func (d *Delivery) Result(ctx context.Context, err error) error {
	if d.retryable && !d.workStarted && !d.completed && ctx.Err() == nil && (d.rejected || handoffTooLarge(err)) {
		return harnessservice.ErrContextLimit
	}
	if errors.Is(err, harnessservice.ErrContextLimit) {
		return errors.New(err.Error())
	}
	return nil
}
