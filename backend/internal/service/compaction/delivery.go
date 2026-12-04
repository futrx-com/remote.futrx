package compaction

import (
	"context"
	"errors"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Delivery observes one receiver attempt. Its state is discarded on retry.
type Delivery struct {
	isContextLimit func(harness.Event) bool
	retryable      bool
	workStarted    bool
	rejected       bool
	completed      bool
}

func (h *Handoff) NewDelivery() Delivery {
	return Delivery{retryable: h.retryableDelivery, isContextLimit: h.receiver.IsContextLimit}
}

// Observe returns true for a native capacity rejection handled internally.
func (d *Delivery) Observe(e harness.Event) bool {
	if !d.retryable {
		return false
	}
	switch e.Type {
	case harness.EventRunCompleted, harness.EventRunInterrupted:
		d.completed = true
	case harness.EventAssistantTextDelta, harness.EventReasoningDelta, harness.EventToolStarted, harness.EventToolCompleted, harness.EventInteractionRequest, harness.EventCollaboration:
		d.workStarted = true
	case harness.EventError, harness.EventRunFailed:
		if !d.workStarted && e.Status != "retrying" && d.isContextLimit != nil && d.isContextLimit(e) {
			d.rejected = true
			return true
		}
	}
	return false
}

// Result reports a recoverable rejection only before the receiver starts work.
func (d *Delivery) Result(ctx context.Context, err error) error {
	if d.retryable && !d.workStarted && !d.completed && ctx.Err() == nil && (d.rejected || errors.Is(err, harness.ErrContextLimit)) {
		return harness.ErrContextLimit
	}
	if errors.Is(err, harness.ErrContextLimit) {
		return errors.New(err.Error())
	}
	return nil
}

// A native rejection advances the candidate only before any receiver work.
func (h *Handoff) RetryAfterOverflow(err error) bool {
	if !h.retryableDelivery || !errors.Is(err, harness.ErrContextLimit) {
		return false
	}
	h.retryableDelivery = false
	if h.incoming != nil {
		h.incoming.reject()
	}
	h.retryCompacted = true
	return true
}

// NativeLimit recognizes normalized protocol errors and common terminal CLI diagnostics.
func NativeLimit(e harness.Event) bool {
	return e.Subtype == "context_limit" || LimitDiagnostic(e.Message)
}

// Match terminal provider diagnostics only. User content and tool output never
// enter this classifier.
func LimitDiagnostic(message string) bool {
	m := strings.ToLower(strings.TrimSpace(message))
	for _, prefix := range []string{"prompt is too long", "prompt too long", "context_length_exceeded", "context length exceeded", "maximum context length", "context window exceeded", "context window limit exceeded", "your input exceeds the context window", "the input exceeds the context window", "your input exceeds the context length", "this model's maximum context length"} {
		if strings.HasPrefix(m, prefix) || strings.HasPrefix(m, "api error: "+prefix) {
			return true
		}
	}
	return false
}
