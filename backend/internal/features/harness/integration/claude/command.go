package claude

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// reasoningEffortArg syntax-checks the selected or saved value. Empty or
// malformed values omit the flag so the CLI picks a default.
func reasoningEffortArg(effort service.ReasoningEffort) string {
	return service.NormalizeCapabilityValue(string(effort))
}
