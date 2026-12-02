package claude

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

//go:embed native_compact.py
var nativeCompactCommand string

func (p *Provider) args(req harness.RunRequest) []string {
	args := []string{
		"-p",
		"--output-format", "stream-json",
		"--include-partial-messages",
		"--verbose",
	}
	if req.ExportsContext() {
		args = append(args, "--tools", "", "--strict-mcp-config", "--setting-sources", "")
	} else if req.Mode == harness.RunModePlan {
		args = append(args, "--permission-mode", string(harness.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	if model := normalizeModelSelection(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := reasoningEffortArg(req.Preferences.ReasoningEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.Preferences.ServiceTier == harness.ServiceTier(fastServiceTier) {
		args = append(args, "--settings", `{"fastMode":true}`)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume", req.ResumeID)
		if req.Fork {
			args = append(args, "--fork-session")
			if req.NativeCheckpoint != "" {
				// Match the Agent SDK's equals-form so a cursor can never be
				// interpreted as a separate CLI option.
				args = append(args, "--resume-session-at="+req.NativeCheckpoint)
			}
		}
	}
	if req.EnableBrowser {
		args = append(args, "--mcp-config", browserMCPConfigPath)
	}
	return args
}

// reasoningEffortArg syntax-checks the selected or saved value. Empty or
// malformed values omit the flag so the CLI picks a default.
func reasoningEffortArg(effort harness.ReasoningEffort) string {
	return harness.NormalizeCapabilityValue(string(effort))
}

func (p *Provider) buildCmd(
	ctx context.Context,
	req harness.RunRequest,
	args []string,
	emit func(harness.Event),
) (*exec.Cmd, string, error) {
	return p.buildCmdForAccount(ctx, req, args, emit, nil)
}

func (p *Provider) buildCmdForAccount(
	ctx context.Context,
	req harness.RunRequest,
	args []string,
	emit func(harness.Event),
	run *accountRun,
) (*exec.Cmd, string, error) {
	cwd := req.Cwd
	if cwd == "" {
		cwd = os.Getenv("HOME")
		if cwd == "" {
			cwd = "/root"
		}
	}

	binary := "claude"
	if req.ProjectID != "" && p.projectPreparer != nil {
		binary = p.profile.CLI.Binary
	}
	if req.ExportsContext() {
		if !req.Fork || req.ResumeID == "" || req.Prompt != "" {
			return nil, "", fmt.Errorf("Claude native compaction requires a retained session and fork")
		}
		args = append([]string{"-I", "-c", nativeCompactCommand, binary, req.ResumeID}, args...)
		if req.ContextOperation == harness.ReadContext {
			args = []string{"-I", "-c", nativeCompactCommand, binary, req.ResumeID, "--export-at", req.NativeCheckpoint}
		}
		binary = "python3"
	}
	if req.ProjectID == "" || p.projectPreparer == nil {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = cwd
		// IS_SANDBOX=1 lets `claude --dangerously-skip-permissions` run under
		// uid 0. The box is single-user and the UI is auto-approve.
		env := os.Environ()
		if run != nil {
			env = isolatedClaudeAuthEnvFor(env, run.hostHome)
		}
		cmd.Env = append(env, "IS_SANDBOX=1")
		cmd.Env = harness.WithRuntimeEnvironment(cmd.Env, req.RuntimeEnv)
		cmd.Stdin = strings.NewReader(req.Prompt)
		return cmd, "", nil
	}

	var credentials *provisioning.CredentialSpec
	if run != nil {
		value := run.credentials.Clone()
		credentials = &value
	}
	project, err := p.projectPreparer.Prepare(ctx, harness.ProjectPreparationRequest{
		ProjectID:      harness.ProjectID(req.ProjectID),
		ConversationID: req.ConversationID,
		EnableBrowser:  req.EnableBrowser,
		Credentials:    credentials,
	}, emit)
	if err != nil {
		return nil, "", err
	}
	prefixEnvironment := []string{"IS_SANDBOX=1", "HOME=/root"}
	var excludedSecrets []string
	var suffixEnvironment []string
	arguments := args
	if run != nil {
		prefixEnvironment = append(prefixEnvironment, "CLAUDE_CONFIG_DIR="+run.containerHome)
		excludedSecrets = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}
		suffixEnvironment = []string{"ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN=", "CLAUDE_CODE_OAUTH_TOKEN="}
		arguments = claudeAccountContainerArgs(run.containerHome, binary, args)
		binary = "sh"
	}
	cmd := harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  prefixEnvironment,
		Secrets:            project.Secrets,
		ExcludedSecrets:    excludedSecrets,
		SuffixEnvironment:  suffixEnvironment,
		RuntimeEnvironment: req.RuntimeEnv,
		Binary:             binary,
		Arguments:          arguments,
	})
	cmd.Stdin = strings.NewReader(req.Prompt)
	return cmd, project.ContainerName, nil
}
