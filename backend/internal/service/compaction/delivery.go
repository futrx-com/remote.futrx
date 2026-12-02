package compaction

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Delivery observes one receiver attempt. Its state is discarded on retry.
type Delivery struct {
	direct      bool
	workStarted bool
	rejected    bool
	completed   bool
}

func (h *Handoff) NewDelivery() Delivery { return Delivery{direct: h.directDelivery} }

// Observe returns true for a native capacity rejection handled internally.
func (d *Delivery) Observe(e harness.Event) bool {
	if !d.direct {
		return false
	}
	switch e.Type {
	case harness.EventRunCompleted:
		d.completed = true
	case harness.EventAssistantTextDelta, harness.EventReasoningDelta, harness.EventToolStarted, harness.EventToolCompleted, harness.EventInteractionRequest, harness.EventCollaboration:
		d.workStarted = true
	case harness.EventError, harness.EventRunFailed:
		if !d.workStarted && e.Status != "retrying" && (e.Subtype == "context_limit" || harness.ContextLimitError(e.Message)) {
			d.rejected = true
			return true
		}
	}
	return false
}

// Result reports a recoverable rejection only before the receiver starts work.
func (d *Delivery) Result(ctx context.Context, err error) error {
	if d.direct && !d.workStarted && ctx.Err() == nil && ((d.rejected && (err != nil || !d.completed)) || errors.Is(err, harness.ErrContextLimit)) {
		return harness.ErrContextLimit
	}
	if errors.Is(err, harness.ErrContextLimit) {
		return errors.New(err.Error())
	}
	return nil
}

// RetryAfterOverflow commits to at most one compacted retry for this send.
func (h *Handoff) RetryAfterOverflow(err error) bool {
	if !h.directDelivery || h.retryCompacted || !errors.Is(err, harness.ErrContextLimit) {
		return false
	}
	h.retryCompacted = true
	return true
}
