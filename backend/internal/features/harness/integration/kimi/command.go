package kimi

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// colorCode matches the terminal colors kimi may add to its diagnostics.
var colorCode = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// errorCode matches one of Kimi's error codes, such as provider.auth_error.
var errorCode = regexp.MustCompile(`^[a-z]+(?:\.[a-z_]+)+$`)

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
// when no turn started, a rate limit, one of Kimi's error codes (see
// codedFailure), or another diagnostic of kimi's own. It returns nil when
// stderr holds no diagnostic.
func classifyFailure(stderr string, started bool) error {
	first, diagnostic := kimiDiagnostic(stderr)
	if diagnostic == "" {
		return nil
	}
	diagnostic = output.TruncateHead(diagnostic, maxDiagnosticBytes)
	failure, ok := strings.CutPrefix(first, promptFailurePrefix)
	code, _, coded := strings.Cut(failure, ": ")
	switch {
	case contextOverflow(first):
		return fmt.Errorf("%w: %s", service.ErrContextLimit, diagnostic)
	case (ok && strings.HasPrefix(failure, noModelPrefix)) || first == loginRequiredTitle || first == providerAuthTitle:
		return fmt.Errorf("%w: %s", adapter.ErrNotSignedIn, diagnostic)
	case !started && ((ok && strings.HasPrefix(failure, missingSessionPrefix) && strings.HasSuffix(failure, missingSessionSuffix)) || first == missingSessionTitle):
		return fmt.Errorf("%w: %s", service.ErrSessionNotFound, diagnostic)
	case first == rateLimitTitle:
		return fmt.Errorf("%w: %s", adapter.ErrRateLimited, diagnostic)
	case ok && coded && errorCode.MatchString(code):
		// Kimi knows no HTTP status here, so an auth error is reported as
		// it is rather than as a missing login.
		return codedFailure(code, 0, diagnostic)
	case strings.HasPrefix(first, diagnosticPrefix):
		return fmt.Errorf("%w: %s", ErrReported, diagnostic)
	default:
		return nil
	}
}

// codedFailure maps one of Kimi's error codes, with the HTTP status of the
// request that failed when known, to the failure the platform handles:
// context.overflow is service.ErrContextLimit, provider.rate_limit
// adapter.ErrRateLimited, provider.auth_error with status 401
// adapter.ErrNotSignedIn, and any other code ErrReported, such as an auth
// error with status 403 for an account whose plan has no Kimi Code. Each
// carries diagnostic.
func codedFailure(code string, status int, diagnostic string) error {
	switch {
	case code == contextOverflowCode:
		return fmt.Errorf("%w: %s", service.ErrContextLimit, diagnostic)
	case code == rateLimitCode:
		return fmt.Errorf("%w: %s", adapter.ErrRateLimited, diagnostic)
	case code == authErrorCode && status == http.StatusUnauthorized:
		return fmt.Errorf("%w: %s", adapter.ErrNotSignedIn, diagnostic)
	default:
		return fmt.Errorf("%w: %s", ErrReported, diagnostic)
	}
}

// kimiDiagnostic returns the first diagnostic line of stderr, the first
// that starts with "error: " or else the first line, without colors, and
// the diagnostic it starts: that line, followed for one of Kimi's own
// errors ("error: <title>", a blank line, "message:", the message) by its
// message. Lines before it, such as Node's warnings, are skipped.
func kimiDiagnostic(stderr string) (first, diagnostic string) {
	lines := strings.Split(strings.TrimSpace(colorCode.ReplaceAllString(stderr, "")), "\n")
	for index := range lines {
		lines[index] = strings.TrimSpace(lines[index])
	}
	if start := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, diagnosticPrefix) }); start > 0 {
		lines = lines[start:]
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

// promptWithSkills returns prompt with skills invoked as Kimi takes them:
// each as /skill:<name> after "Use these skills:", ahead of the prompt.
func promptWithSkills(skills []string, prompt string) string {
	if len(skills) == 0 {
		return prompt
	}
	invocation := useSkills + " /skill:" + strings.Join(skills, " /skill:")
	if prompt == "" {
		return invocation
	}
	return invocation + "\n\n" + prompt
}
