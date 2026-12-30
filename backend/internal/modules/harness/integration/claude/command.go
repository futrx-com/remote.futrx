package claude

import (
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
)

// runArgs returns claude's arguments for a turn of req, and the project
// instructions to pass in a file instead, when they cannot travel in one
// argument: too long, or holding a NUL byte.
func runArgs(req service.RunRequest) ([]string, string) {
	args := baseArgs()
	if req.Overrides != nil {
		args = append(args, "--permission-mode", "dontAsk")
	} else if req.Mode == service.RunModePlan {
		args = append(args, "--permission-mode", string(service.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	return withSession(args, req)
}

// exportArgs returns claude's arguments for a compaction of the session req
// forks: no tools, MCP servers, or settings beyond the compaction's own,
// and the instructions to pass in a file instead, as runArgs does.
func exportArgs(req service.RunRequest) ([]string, string) {
	args := append(baseArgs(), "--tools", "", "--strict-mcp-config", "--setting-sources", "")
	return withSession(args, req)
}

// baseArgs returns the arguments every headless claude process starts
// with: stream-json output with partial messages.
func baseArgs() []string {
	return []string{"-p", "--output-format", "stream-json", "--include-partial-messages", "--verbose"}
}

// withSession adds to args the model, effort, and Fast mode of req, the
// session it resumes or forks, at its checkpoint when set, and its project
// instructions, and returns the instructions too large for an argument.
func withSession(args []string, req service.RunRequest) ([]string, string) {
	if model := normalizeModelSelection(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := service.NormalizeCapabilityValue(string(req.Preferences.ReasoningEffort)); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.Preferences.ServiceTier == service.ServiceTier(fastServiceTier) {
		args = append(args, "--settings", fastModeSettings)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume", req.ResumeID)
		if req.Fork {
			args = append(args, "--fork-session")
			if req.NativeCheckpoint != "" {
				// The equals form, as the Agent SDK passes it, so a cursor can
				// never be read as an option of its own.
				args = append(args, "--resume-session-at="+req.NativeCheckpoint)
			}
		}
	}
	if req.ProjectID != "" {
		// Project rules can change between turns of one Claude session.
		args = append(args, "--system-prompt-snapshot", "off")
	}
	if req.Overrides != nil {
		return args, ""
	}
	instructions := req.Instructions.Text()
	if instructions == "" {
		return args, ""
	}
	if len(instructions) > maxInlineInstructionsBytes || strings.IndexByte(instructions, 0) >= 0 {
		return args, instructions
	}
	return append(args, "--append-system-prompt", instructions), ""
}

// autoCompactionEnv returns the variables that make Claude Code follow
// rules: none for its own defaults, DISABLE_AUTO_COMPACT when its compaction
// is off, and its threshold when one is set.
func autoCompactionEnv(rules compaction.AutoRules) []string {
	var env []string
	if !rules.Enabled {
		env = append(env, disableAutoCompactEnv)
	}
	if rules.ThresholdPercent > 0 {
		env = append(env, autoCompactPercentVariable+"="+strconv.Itoa(rules.ThresholdPercent))
	}
	return env
}

// promptWithSkills returns prompt with skills invoked the way `claude -p`
// takes them: the first as the slash command that starts the message, the
// only one it runs directly, and the others named after it, so Claude loads
// them itself. Before any handed-over history, the command stays first.
func promptWithSkills(skills []string, prompt string) string {
	if len(skills) == 0 {
		return prompt
	}
	invocation := "/" + skills[0]
	if len(skills) > 1 {
		invocation += "\n\n" + alsoUseSkills + " /" + strings.Join(skills[1:], " /")
	}
	if prompt == "" {
		return invocation
	}
	return invocation + "\n\n" + prompt
}
