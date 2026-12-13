package vendors

import (
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// ErrMalformed means a key cannot be one: it is empty or holds spaces or
// control characters.
var ErrMalformed = fmt.Errorf("the key is not a valid API key: %w", auth.ErrAPIKeyRejected)

// ErrUnavailable means the vendor could not say whether it takes a key.
var ErrUnavailable = errors.New("the key could not be checked with the vendor")

// ErrTokenPlanUnavailable means MiniMax gave no usable answer about a
// Token Plan key's limits.
var ErrTokenPlanUnavailable = errors.New("MiniMax Token Plan limits are temporarily unavailable")
