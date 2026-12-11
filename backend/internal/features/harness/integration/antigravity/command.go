package antigravity

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// projectRule returns the always-on agy rule file installed in a project
// container under /root/.gemini/config/rules to carry Remote's platform
// instructions, or nil when there are none.
func projectRule(platform string) *provisioning.RuntimeAsset {
	if platform == "" {
		return nil
	}
	const rules = "/root/.gemini/config/rules/"
	return &provisioning.RuntimeAsset{
		Path:     rules + "remote-project.md",
		HashPath: rules + ".remote-project.sha256",
		Content:  []byte("---\ntrigger: always_on\n---\n\n" + platform + "\n"),
	}
}

// effortFlag returns the --effort value for effort. agy takes none, low,
// medium, high, xhigh, and max; the older shared value "minimal" becomes
// low, and any other syntactically safe value passes through.
func effortFlag(effort service.ReasoningEffort) string {
	if strings.EqualFold(strings.TrimSpace(string(effort)), "minimal") {
		return "low"
	}
	return service.NormalizeCapabilityValue(string(effort))
}

// isSignInError reports whether agy output says it is not signed in: it
// mentions signing in, being signed out, not being authenticated, or
// authentication being required or failing, in any case.
func isSignInError(output string) bool {
	lowered := strings.ToLower(output)
	for _, phrase := range []string{"sign in", "signed out", "not authenticated", "authentication required", "authentication failed"} {
		if strings.Contains(lowered, phrase) {
			return true
		}
	}
	return false
}

// promptWithSkills returns prompt with skills invoked as agy takes them: a
// slash command for each, starting the message, which agy expands itself,
// also over stream-json input.
func promptWithSkills(skills []string, prompt string) string {
	if len(skills) == 0 {
		return prompt
	}
	invocation := "/" + strings.Join(skills, " /")
	if prompt == "" {
		return invocation
	}
	return invocation + "\n\n" + prompt
}
