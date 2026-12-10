package provisioning

import (
	_ "embed"
	"strings"
)

//go:embed assets/AGENTS.md
var instructionsTemplate []byte

// InstructionsTemplate returns the embedded platform AGENTS.md guidance with
// every {{PUBLIC_HOSTNAME}} placeholder replaced by publicHostname, trimmed,
// lower-cased, and without a trailing dot. Each call returns a new slice.
func InstructionsTemplate(publicHostname string) []byte {
	hostname := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(publicHostname)), ".")
	return []byte(strings.ReplaceAll(
		string(instructionsTemplate),
		publicHostnamePlaceholder,
		hostname,
	))
}
