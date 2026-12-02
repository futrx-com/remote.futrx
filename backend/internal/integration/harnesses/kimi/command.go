package kimi

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// containerKimiHome is the KIMI_CODE_HOME inside a project container — where
// kimi-code reads its OAuth credentials, config, and sessions.
const containerKimiHome = "/root/.kimi-code"

func (p *Provider) args(req harness.RunRequest) []string {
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

	var input io.Reader
	binary := "kimi"
	if req.ProjectID != "" && p.projectPreparer != nil {
		binary = p.profile.CLI.Binary
	}
	if req.ExportsContext() {
		if !req.Fork || req.ResumeID == "" || req.Prompt != "" || req.NativeCheckpoint != "" {
			return nil, "", errors.New("Kimi compaction requires a current, completed source session")
		}
		args = []string{"-I", "-c", nativeCompactCommand, binary, req.ResumeID}
		if req.ContextOperation == harness.ReadContext {
			args = append(args, "--export")
		}
		binary = "python3"
	} else if len(req.Prompt) > 120<<10 {
		// Switch transport before reaching Linux MAX_ARG_STRLEN. Ordinary short
		// prompts keep using the configured kimi executable directly.
		// The pinned npm CLI reads -p from process.argv. Populate it inside
		// Node so a full context never crosses the OS single-argument limit.
		args = append([]string{"-c", kimiPrintLauncher, binary, kimiPrintModule}, args[2:]...)
		binary = "sh"
		input = strings.NewReader(req.Prompt)
	}
	if req.ProjectID == "" || p.projectPreparer == nil {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = cwd
		cmd.Stdin = input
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
	cmd.Stdin = input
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

const kimiPrintLauncher = `entry=$(command -v "$0") || exit 1
module=$1
shift
exec node --input-type=module -e "$module" "$entry" "$@"`

const kimiPrintModule = `import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
const entry = realpathSync(process.argv[1]);
process.argv = [process.execPath, entry, "-p", readFileSync(0, "utf8"), ...process.argv.slice(2)];
await import(pathToFileURL(entry).href);`
