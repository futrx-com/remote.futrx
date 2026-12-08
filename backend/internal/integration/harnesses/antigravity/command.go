package antigravity

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

// printTimeout bounds one agy print-mode run. The CLI default (5m) is far too
// small for real agent work; runs are cancelled by the app's own run lifecycle
// well before this backstop.
const printTimeout = "240m"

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

func (p *Provider) args(req harness.RunRequest) []string {
	// agy takes the prompt via --print (positional value). Default mode disables
	// interactive permission prompts for headless execution. Plan uses agy's
	// native mode and deliberately omits that bypass.
	args := []string{"--print", req.Prompt, "--print-timeout", printTimeout}
	if req.TrackInputAcceptance {
		args = []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", printTimeout}
	}
	if req.Mode == harness.RunModePlan {
		args = append(args, "--mode", string(harness.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	if model := strings.TrimSpace(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := effortFlag(req.Preferences.ReasoningEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.ResumeID != "" {
		args = append(args, "--conversation", req.ResumeID)
	}
	return args
}

// effortFlag preserves the legacy mappings for Remote's older shared effort
// ladder, then forwards any other syntactically safe value.
func effortFlag(effort harness.ReasoningEffort) string {
	switch strings.ToLower(strings.TrimSpace(string(effort))) {
	case "none", "minimal", "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh":
		return "high"
	default:
		return harness.NormalizeCapabilityValue(string(effort))
	}
}

func (p *Provider) buildCmd(
	ctx context.Context,
	req harness.RunRequest,
	args []string,
	emit func(harness.Event),
) (*exec.Cmd, string, error) {
	cwd := req.Cwd
	if cwd == "" {
		cwd = os.Getenv("HOME")
		if cwd == "" {
			cwd = "/root"
		}
	}

	if req.ProjectID == "" || p.projectPreparer == nil {
		cmd := exec.CommandContext(ctx, "agy", args...)
		cmd.Dir = cwd
		cmd.Env = harness.WithRuntimeEnvironment(os.Environ(), req.RuntimeEnv)
		setStreamInput(cmd, req)
		return cmd, "", nil
	}

	project, err := p.projectPreparer.Prepare(ctx, harness.ProjectPreparationRequest{
		ProjectID:        harness.ProjectID(req.ProjectID),
		ConversationID:   req.ConversationID,
		EnableBrowser:    req.EnableBrowser,
		InstructionAsset: projectRule(req.Instructions.Platform),
	}, emit)
	if err != nil {
		return nil, "", err
	}
	cmd := harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=" + containerAgentHome},
		Secrets:            project.Secrets,
		RuntimeEnvironment: req.RuntimeEnv,
		Binary:             p.binary,
		Arguments:          args,
	})
	setStreamInput(cmd, req)
	return cmd, project.ContainerName, nil
}

func setStreamInput(cmd *exec.Cmd, req harness.RunRequest) {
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
