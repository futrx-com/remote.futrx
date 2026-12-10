package kimi

import (
	"context"
	"io"
	"os/exec"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// projectAgent returns the Kimi agent file installed in a project container and
// passed with --agent-file on new project chats. Its prompt is Kimi's own base
// prompt, then the platform instructions, then the workspace's AGENTS.md text.
// It returns nil when there are no platform instructions.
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

// kimiPrintCommand builds the print-mode command for args, which must begin
// with "-p" and the prompt. A prompt over 120 KiB is sent on stdin through a
// small sh and Node launcher instead, so it never hits Linux's single-argument
// size limit; shorter prompts run binary directly.
func kimiPrintCommand(ctx context.Context, target harnessruntime.Target, binary string, req service.RunRequest, args []string) *exec.Cmd {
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
