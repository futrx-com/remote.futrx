package antigravity

import (
	"encoding/json"
	"os/exec"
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

// effortFlag preserves the legacy mappings for Remote's older shared effort
// ladder, then forwards any other syntactically safe value.
func effortFlag(effort service.ReasoningEffort) string {
	switch strings.ToLower(strings.TrimSpace(string(effort))) {
	case "none", "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh":
		return "high"
	default:
		return service.NormalizeCapabilityValue(string(effort))
	}
}

// setStreamInput sets cmd's stdin, for tracked runs only, to the prompt as one
// stream-json user event followed by EOF, so agy runs a single turn. Untracked
// runs pass the prompt in argv and keep stdin unchanged.
func setStreamInput(cmd *exec.Cmd, req service.RunRequest) {
	if !req.TrackInputAcceptance {
		return
	}
	// Documented agy stdin protocol: one user event followed by EOF runs one
	// turn and exits. Prompt bytes never pass through a shell or argv.
	encoded, _ := json.Marshal(struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}{Event: "user", Message: struct {
		Content string `json:"content"`
	}{Content: req.Prompt}})
	cmd.Stdin = strings.NewReader(string(encoded) + "\n")
}
