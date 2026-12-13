package service

import (
	"fmt"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// receiverCapacity is what a handoff must fit in the receiver: its context
// window and its model's token counter, either of which may be missing, its
// handoff rules, and the most one message to its CLI may hold.
type receiverCapacity struct {
	window   int64
	codec    harnesscompaction.TokenCounter
	rules    harnesscompaction.HandoffRules
	maxBytes int
}

// check reports harness.ErrPromptTransportLimit when message, the input the
// CLI receives, is larger than the CLI takes in one message;
// harness.ErrContextLimit when the fields and message do not fit in the
// rules' share of the window after occupied tokens; and
// run.ErrUnmeasuredHandoff when the tokens cannot be measured. Without a
// tokenizer, tokens are estimated as the rules say. Each field is counted
// separately because model tokens cannot span messages.
func (c receiverCapacity) check(occupied int64, message string, fields ...string) error {
	if c.maxBytes > 0 && len(message) > c.maxBytes {
		return fmt.Errorf("%w: the message is %d bytes, and the CLI takes at most %d", harnessservice.ErrPromptTransportLimit, len(message), c.maxBytes)
	}
	if c.window <= 0 {
		return fmt.Errorf("%w: receiver did not report a context window", run.ErrUnmeasuredHandoff)
	}
	available := c.rules.Budget(c.window) - occupied
	for _, field := range append(fields, message) {
		if field == "" {
			continue
		}
		count, err := c.count(field)
		if err != nil {
			return err
		}
		available -= int64(count)
	}
	if available < 0 {
		return harnessservice.ErrContextLimit
	}
	return nil
}

// count returns the tokens of field: counted by the model's tokenizer, or
// estimated as the rules say when there is none.
func (c receiverCapacity) count(field string) (int, error) {
	if c.codec == nil {
		if count, ok := c.rules.Estimate(field); ok {
			return count, nil
		}
		return 0, fmt.Errorf("%w: no tokenizer for the selected model", run.ErrUnmeasuredHandoff)
	}
	count, err := c.codec.Count(field)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", run.ErrUnmeasuredHandoff, err)
	}
	return count, nil
}
