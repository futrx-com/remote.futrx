package compaction

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// receiverCapacity is the receiving model's context window in tokens and the
// tokenizer used to measure input against it. A zero window or nil codec means
// the budget cannot be measured.
type receiverCapacity struct {
	window int64
	codec  TokenCounter
}

// Each field is tokenized separately because model tokens cannot span messages.
func (c receiverCapacity) check(occupied int64, fields ...string) error {
	if c.window <= 0 {
		return fmt.Errorf("%w: receiver did not report a context window", errUnmeasured)
	}
	if c.codec == nil {
		return fmt.Errorf("%w: no tokenizer for the selected model", errUnmeasured)
	}
	available := c.window - occupied
	for _, field := range fields {
		if field == "" {
			continue
		}
		count, err := c.codec.Count(field)
		if err != nil {
			return fmt.Errorf("%w: %v", errUnmeasured, err)
		}
		available -= int64(count)
	}
	if available < 0 {
		return service.ErrContextLimit
	}
	return nil
}
