package withclaude

import (
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// ErrProjectRequired means a run or a handoff was asked for outside a
// project: these harnesses run in project containers only.
var ErrProjectRequired = errors.New("Claude Code with other models runs in project chats")

// ErrNoKey means a call needed the vendor's key and the login has none.
var ErrNoKey = errors.New("no API key is configured; add one in Settings → Harnesses")

// ErrMalformedKey means a key cannot be one: it is empty or holds spaces
// or control characters.
var ErrMalformedKey = fmt.Errorf("the key is not a valid API key: %w", auth.ErrAPIKeyRejected)

// ErrKeyCheckUnavailable means the vendor could not say whether it takes a
// key.
var ErrKeyCheckUnavailable = errors.New("the key could not be checked with the vendor")
