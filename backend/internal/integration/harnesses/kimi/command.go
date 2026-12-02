package kimi

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"os/exec"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// containerKimiHome is the KIMI_CODE_HOME inside a project container — where
// kimi-code reads its OAuth credentials, config, and sessions.
const containerKimiHome = "/root/.kimi-code"

func (p *Provider) args(req harness.RunRequest) []string {
	// kimi-code takes the prompt as a positional argument (NOT stdin). Print
	// mode (`-p`) supplies the provider's normal non-interactive behavior.
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if model := normalizeKimiModel(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if req.ResumeID != "" {
		args = append(args, "--session", req.ResumeID)
	}
	return args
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

	binary := "kimi"
	if req.ProjectID != "" && p.projectPreparer != nil {
		binary = p.profile.CLI.Binary
	}
	if req.CompactSession {
		if !req.Fork || req.ResumeID == "" || req.Prompt != "" || req.NativeCheckpoint != "" {
			return nil, "", errors.New("Kimi compaction requires a current, completed source session")
		}
		args = []string{"-I", "-c", nativeCompactCommand, binary, req.ResumeID}
		binary = "python3"
	}
	if req.ProjectID == "" || p.projectPreparer == nil {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = cwd
		cmd.Env = append(os.Environ(), "KIMI_CODE_HOME="+hostKimiHome())
		cmd.Env = harness.WithRuntimeEnvironment(cmd.Env, req.RuntimeEnv)
		return cmd, "", nil
	}

	project, err := p.projectPreparer.Prepare(ctx, harness.ProjectPreparationRequest{
		ProjectID:      harness.ProjectID(req.ProjectID),
		ConversationID: req.ConversationID,
		EnableBrowser:  req.EnableBrowser,
	}, emit)
	if err != nil {
		return nil, "", err
	}
	cmd := harnessruntime.BuildContainerCommand(ctx, harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=/root", "KIMI_CODE_HOME=" + containerKimiHome},
		Secrets:            project.Secrets,
		RuntimeEnvironment: req.RuntimeEnv,
		Binary:             binary,
		Arguments:          args,
	})
	return cmd, project.ContainerName, nil
}

func hostKimiHome() string {
	if v := os.Getenv("KIMI_CODE_HOME"); v != "" {
		return v
	}
	if home := os.Getenv("HOME"); home != "" {
		return home + "/.kimi-code"
	}
	return "/root/.kimi-code"
}

//go:embed native_compact.py
var nativeCompactCommand string
