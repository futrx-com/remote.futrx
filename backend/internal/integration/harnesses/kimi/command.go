package kimi

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

// containerKimiHome is the KIMI_CODE_HOME inside a project container — where
// kimi-code reads its OAuth credentials, config, and sessions.
const containerKimiHome = "/root/.kimi-code"
const projectAgentPath = containerKimiHome + "/agents/remote-project.md"

func projectAgent(platform string) *provisioning.RuntimeAsset {
	if platform == "" {
		return nil
	}
	// A custom SYSTEM.md can omit Kimi's workspace section. Use its native
	// variable after Remote defaults so workspace text is literal and wins.
	const base = `---
name: remote-project
description: Remote project agent
---

${base_prompt}

`
	const workspace = "\n\n# Project instruction files\n\n${agents_md}\n"
	return &provisioning.RuntimeAsset{
		Path:     projectAgentPath,
		HashPath: containerKimiHome + "/agents/.remote-project.sha256",
		Content:  []byte(base + platform + workspace),
	}
}

func (p *Provider) args(req harness.RunRequest) []string {
	args := []string{"-p", req.Prompt, "--output-format", "stream-json"}
	if model := normalizeKimiModel(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if req.ResumeID != "" {
		args = append(args, "--session", req.ResumeID)
	} else if req.ProjectID != "" && req.Instructions.Platform != "" {
		args = append(args, "--agent-file", projectAgentPath)
	}
	return args
}

func kimiPrintCommand(ctx context.Context, target harnessruntime.Target, binary string, req harness.RunRequest, args []string) *exec.Cmd {
	var input io.Reader
	if len(req.Prompt) > 120<<10 {
		// Switch transport before reaching Linux MAX_ARG_STRLEN. Ordinary short
		// prompts keep using the configured kimi executable directly.
		// The pinned npm CLI reads -p from process.argv. Populate it inside
		// Node so a full context never crosses the OS single-argument limit.
		args = append([]string{"-c", kimiPrintLauncher, binary, kimiPrintModule}, args[2:]...)
		binary = "sh"
		input = strings.NewReader(req.Prompt)
	}
	cmd := target.Command(ctx, binary, args...)
	cmd.Stdin = input
	return cmd
}

func (p *Provider) prepareCommand(ctx context.Context, req harness.RunRequest, emit func(harness.Event)) (harnessruntime.Target, string, error) {
	var target harnessruntime.Target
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
	if req.ProjectID == "" || p.projectPreparer == nil {
		target.Dir = cwd
		target.Env = harness.WithRuntimeEnvironment(append(os.Environ(), "KIMI_CODE_HOME="+hostKimiHome()), req.RuntimeEnv)
		return target, binary, nil
	}

	project, err := p.projectPreparer.Prepare(ctx, harness.ProjectPreparationRequest{
		ProjectID:        harness.ProjectID(req.ProjectID),
		ConversationID:   req.ConversationID,
		EnableBrowser:    req.EnableBrowser,
		InstructionAsset: projectAgent(req.Instructions.Platform),
	}, emit)
	if err != nil {
		return target, "", err
	}
	target.Container = &harnessruntime.ContainerCommandSpec{
		ContainerName:      project.ContainerName,
		PrefixEnvironment:  []string{"HOME=/root", "KIMI_CODE_HOME=" + containerKimiHome},
		Secrets:            project.Secrets,
		RuntimeEnvironment: req.RuntimeEnv,
	}
	return target, binary, nil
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

const kimiPrintLauncher = `entry=$(command -v "$0") || exit 1
module=$1
shift
exec node --input-type=module -e "$module" "$entry" "$@"`

const kimiPrintModule = `import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
const entry = realpathSync(process.argv[1]);
process.argv = [process.execPath, entry, "-p", readFileSync(0, "utf8"), ...process.argv.slice(2)];
await import(pathToFileURL(entry).href);`
