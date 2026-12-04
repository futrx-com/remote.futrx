package claude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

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
	if req.ProjectID != "" {
		// Project rules can change between turns in the same Claude session.
		args = append(args, "--system-prompt-snapshot", "off")
	}
	if instructions := req.Instructions.Text(); instructions != "" {
		args = append(args, "--append-system-prompt", instructions)
	}
	return args
}

// Use Claude's file flag for instructions that cannot travel in a single exec argument.
func (p *Provider) runArgs(ctx context.Context, target harnessruntime.Target, req harness.RunRequest) ([]string, func(), error) {
	instructions := req.Instructions.Text()
	if len(instructions) <= 120<<10 && strings.IndexByte(instructions, 0) < 0 {
		return p.args(req), nil, nil
	}
	dir, err := target.PrivateDir(ctx)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = target.RemovePrivateDir(ctx, dir) }
	path := filepath.Join(dir, "instructions.md")
	write := target.Command(ctx, "sh", "-c", `cat > "$1"`, "write-instructions", path)
	write.Stdin = strings.NewReader(instructions)
	if err := write.Run(); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("write Claude system instructions: %w", err)
	}
	req.Instructions = harness.ProjectInstructions{}
	return append(p.args(req), "--append-system-prompt-file", path), cleanup, nil
}

// reasoningEffortArg syntax-checks the selected or saved value. Empty or
// malformed values omit the flag so the CLI picks a default.
func reasoningEffortArg(effort harness.ReasoningEffort) string {
	return harness.NormalizeCapabilityValue(string(effort))
}

func (p *Provider) prepareCommand(ctx context.Context, req harness.RunRequest, emit func(harness.Event), run *accountRun) (harnessruntime.Target, string, error) {
	var target harnessruntime.Target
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
	if req.ProjectID == "" || p.projectPreparer == nil {
		target.Dir = cwd
		// IS_SANDBOX=1 lets `claude --dangerously-skip-permissions` run under
		// uid 0. The box is single-user and the UI is auto-approve.
		env := os.Environ()
		if run != nil {
			env = isolatedClaudeAuthEnvFor(env, run.hostHome)
		}
		target.Env = harness.WithRuntimeEnvironment(append(env, "IS_SANDBOX=1"), req.RuntimeEnv)
		return target, binary, nil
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
		return target, "", err
	}
	prefixEnvironment := []string{"IS_SANDBOX=1", "HOME=/root"}
	var excludedSecrets []string
	var suffixEnvironment []string
	if run != nil {
		prefixEnvironment = append(prefixEnvironment, "CLAUDE_CONFIG_DIR="+run.containerHome)
		excludedSecrets = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}
		suffixEnvironment = []string{"ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN=", "CLAUDE_CODE_OAUTH_TOKEN="}
		target.Wrap = func(name string, args []string) (string, []string) {
			return "sh", claudeAccountContainerArgs(run.containerHome, name, args)
		}
	}
	target.Container = &harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  prefixEnvironment,
		Secrets:            project.Secrets,
		ExcludedSecrets:    excludedSecrets,
		SuffixEnvironment:  suffixEnvironment,
		RuntimeEnvironment: req.RuntimeEnv,
	}
	return target, binary, nil
}
