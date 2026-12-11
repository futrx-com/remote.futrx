package service

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// receiverCapacity is the receiver's context window and its model's token
// counter. Either may be missing, in which case nothing can be measured.
type receiverCapacity struct {
	window int64
	codec  TokenCounter
}

// check reports harness.ErrContextLimit when the fields do not fit in what
// is left of the window after occupied tokens, and run.ErrUnmeasuredHandoff
// when that cannot be measured. Each field is tokenized separately because
// model tokens cannot span messages.
func (c receiverCapacity) check(occupied int64, fields ...string) error {
	if c.window <= 0 {
		return fmt.Errorf("%w: receiver did not report a context window", run.ErrUnmeasuredHandoff)
	}
	if c.codec == nil {
		return fmt.Errorf("%w: no tokenizer for the selected model", run.ErrUnmeasuredHandoff)
	}
	available := c.window - occupied
	for _, field := range fields {
		if field == "" {
			continue
		}
		count, err := c.codec.Count(field)
		if err != nil {
			return fmt.Errorf("%w: %v", run.ErrUnmeasuredHandoff, err)
		}
		available -= int64(count)
	}
	if available < 0 {
		return harness.ErrContextLimit
	}
	return nil
}
