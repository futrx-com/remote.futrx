package kimi

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/shared/output"
)

// colorCode matches the terminal colors kimi may add to its diagnostics.
var colorCode = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// projectAgent returns the Kimi agent file installed in a project container
// and passed with --agent-file on new project sessions. Its prompt is
// Kimi's own base prompt, then the platform instructions, then the
// workspace's AGENTS.md text. It returns nil when there are no platform
// instructions.
func projectAgent(platform string) *provisioning.RuntimeAsset {
	if platform == "" {
		return nil
	}
	return &provisioning.RuntimeAsset{
		Path:     projectAgentPath,
		HashPath: projectAgentHashPath,
		Content:  []byte(projectAgentHeader + platform + projectAgentWorkspace),
	}
}

// largePrompt reports whether prompt goes to kimi on stdin rather than as
// an argument.
func largePrompt(prompt string) bool {
	return len(prompt) > largePromptBytes
}

// classifyFailure maps kimi's stderr to a typed error carrying kimi's
// diagnostic: a full context window, a missing login, a missing session
// when no turn started, a rate limit, or another diagnostic of kimi's own.
// It returns nil when stderr holds no diagnostic.
func classifyFailure(stderr string, started bool) error {
	first, diagnostic := kimiDiagnostic(stderr)
	if diagnostic == "" {
		return nil
	}
	diagnostic = output.TruncateHead(diagnostic, maxDiagnosticBytes)
	failure, ok := strings.CutPrefix(first, promptFailurePrefix)
	switch {
	case contextOverflow(first):
		return fmt.Errorf("%w: %s", service.ErrContextLimit, diagnostic)
	case (ok && strings.HasPrefix(failure, noModelPrefix)) || first == loginRequiredTitle || first == providerAuthTitle:
		return fmt.Errorf("%w: %s", adapter.ErrNotSignedIn, diagnostic)
	case !started && ((ok && strings.HasPrefix(failure, missingSessionPrefix) && strings.HasSuffix(failure, missingSessionSuffix)) || first == missingSessionTitle):
		return fmt.Errorf("%w: %s", service.ErrSessionNotFound, diagnostic)
	case first == rateLimitTitle:
		return fmt.Errorf("%w: %s", adapter.ErrRateLimited, diagnostic)
	case strings.HasPrefix(first, diagnosticPrefix):
		return fmt.Errorf("%w: %s", ErrReported, diagnostic)
	default:
		return nil
	}
}

// kimiDiagnostic returns the first line of stderr, without colors, and the
// diagnostic it starts: that line, followed for one of Kimi's own errors
// ("error: <title>", a blank line, "message:", the message) by its message.
func kimiDiagnostic(stderr string) (first, diagnostic string) {
	lines := strings.Split(strings.TrimSpace(colorCode.ReplaceAllString(stderr, "")), "\n")
	for index := range lines {
		lines[index] = strings.TrimSpace(lines[index])
	}
	first = lines[0]
	if len(lines) >= 4 && lines[1] == "" && lines[2] == kimiErrorMessageHeading && lines[3] != "" {
		return first, first + ": " + lines[3]
	}
	return first, first
}

// contextOverflow reports whether kimi's first stderr line says the prompt
// exceeded the model's context window: an APIContextOverflowError from a
// failed prompt or compaction, Kimi's own context overflow error, or a
// generic context-limit diagnostic.
func contextOverflow(line string) bool {
	diagnostic, ok := strings.CutPrefix(line, promptFailurePrefix)
	diagnostic = strings.TrimPrefix(diagnostic, compactionFailurePrefix)
	return (ok && strings.HasPrefix(diagnostic, contextOverflowPrefix)) || line == contextOverflowTitle || compaction.LimitDiagnostic(line)
}
