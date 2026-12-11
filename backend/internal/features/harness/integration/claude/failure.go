package claude

import (
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// classifyFailure maps a failed run to a typed error from what claude said
// on stderr and in its failed result. Before a turn started, the fork
// checkpoint or the resumed session the run named being missing, or the
// checkpoint flag being unknown to an older CLI, may be recovered from by
// the caller; after it, never, since claude already took the input. A
// failure the protocol typed keeps its type; otherwise a missing login, a
// full context window, and a usage limit are recognized. It returns nil
// for anything else.
func classifyFailure(failure adapter.Failure) error {
	req := failure.Run.Request
	said := failure.Stderr
	if failure.Event != nil {
		said += "\n" + failure.Event.Message
	}
	if !failure.Started {
		if checkpointUnavailable(said, req.NativeCheckpoint) {
			return fmt.Errorf("%w: Claude cannot fork at the selected message", service.ErrNativeCheckpointUnavailable)
		}
		if sessionMissing(said, req.ResumeID) {
			return fmt.Errorf("%w: Claude cannot resume the selected session", service.ErrSessionNotFound)
		}
	}
	if failure.Event != nil && failure.Event.Err != nil {
		return nil
	}
	for _, line := range strings.Split(said, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, notSignedInPrefix):
			return adapter.ErrNotSignedIn
		case compaction.LimitDiagnostic(line):
			return service.ErrContextLimit
		case usageLimitMessage(line):
			return adapter.ErrRateLimited
		}
	}
	return nil
}

// sessionMissing reports whether claude said the session id does not
// exist. Recovery stays narrow: an authentication, tool, or model error
// mentioning a missing resource must not start a new native session.
func sessionMissing(said, id string) bool {
	return id != "" && strings.Contains(said, missingSessionPrefix+id)
}

// checkpointUnavailable reports whether claude said it cannot resume at
// checkpoint: the message is unknown, or the CLI does not know
// --resume-session-at. Never retry by dropping only the boundary: that
// would restore the turns the fork discarded.
func checkpointUnavailable(said, checkpoint string) bool {
	if checkpoint == "" {
		return false
	}
	return strings.Contains(said, missingCheckpointPrefix+checkpoint) || strings.Contains(said, unsupportedCheckpoint)
}

// usageLimitMessage reports whether one of claude's messages says a usage or
// rate limit stopped it.
func usageLimitMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	return strings.HasPrefix(message, "you've hit your ") && strings.Contains(message, "limit") ||
		strings.HasPrefix(message, "usage limit reached") || strings.HasPrefix(message, "api error: 429") ||
		strings.HasPrefix(message, "api error: request rejected (429)") ||
		strings.HasPrefix(message, "rate limit reached")
}
