// Package usersetup restores project-owned tools inside a prepared container.
package usersetup

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"strings"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/service"
)

// Provisioner runs the project-owned /workspace/setup.sh inside a container
// and records each successful script revision, so it is not replayed.
type Provisioner struct{ runner corelxd.Runner }

// NewProvisioner returns a user-setup provisioner backed by runner.
func NewProvisioner(runner corelxd.Runner) *Provisioner { return &Provisioner{runner: runner} }

// Ensure restores setup once per script revision in each container. Explicit
// environment values also support multiline secrets, which LXD config rejects.
func (p *Provisioner) Ensure(ctx context.Context, containerName string, environment map[string]string) error {
	return p.run(ctx, containerName, environment, false)
}

// Verify runs the setup script even when its revision already succeeded, and
// reports service.ErrSetupFailed when the script is missing, not executable,
// or fails.
func (p *Provisioner) Verify(ctx context.Context, containerName string, environment map[string]string) error {
	return p.run(ctx, containerName, environment, true)
}

// run executes the setup wrapper in the container as root from /workspace,
// passing environment as --env values; verify bypasses the success marker and
// requires the script. A failing or overlong guest script is reported as
// service.ErrSetupFailed; transport, LXD and marker failures are returned
// unclassified. Failure output is redacted by failureOutput.
func (p *Provisioner) run(ctx context.Context, containerName string, environment map[string]string, verify bool) error {
	if !p.runner.Available() {
		return corelxd.ErrUnavailable
	}
	args := []string{"exec", containerName, "--cwd", "/workspace", "--user", "0", "--group", "0"}
	keys := make([]string, 0, len(environment))
	for key := range environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		args = append(args, "--env", key+"="+environment[key])
	}
	args = append(args, "--", "timeout", "--kill-after=5s", "15m", "bash", "-c", setupCommand, "remote-user-setup", setupScriptPath, setupMarkerPath)
	if verify {
		args = append(args, "true")
	}
	// Setup output may contain credentials. Do not stream it into an outer log.
	ctx = corelxd.WithCaptureLimit(corelxd.WithOutput(ctx, io.Discard), setupOutputLimit)
	out, err := corelxd.RunWithTimeout(ctx, p.runner, setupRunTimeout, args...)
	if err != nil {
		var exitErr *exec.ExitError
		scriptFailed := errors.As(err, &exitErr) && (exitErr.ExitCode() == 78 || exitErr.ExitCode() == 124)
		if ctx.Err() != nil {
			err = ctx.Err()
			scriptFailed = false
		}
		failure := fmt.Errorf("run %s: %w; %s", setupScriptPath, err, failureOutput(out, environment))
		if scriptFailed {
			return fmt.Errorf("%w: %w", service.ErrSetupFailed, failure)
		}
		return failure
	}
	return nil
}

// failureOutput returns setup output safe to attach to an error: every
// environment value is redacted (raw, JSON-escaped and base64) and only the
// last 4096 bytes are kept. When the capture limit was hit and there are
// secrets, it returns a fixed notice instead, since a secret may be split.
func failureOutput(text string, environment map[string]string) string {
	// A capture boundary may split a secret. Avoid publishing partial values.
	if len(text) >= setupOutputLimit && len(environment) > 0 {
		return "setup output exceeded the capture limit"
	}
	var secrets []string
	for key, value := range environment {
		// Git's count of settings is a small number, found all over the text.
		if value == "" || key == "GIT_CONFIG_COUNT" {
			continue
		}
		quoted, _ := json.Marshal(value)
		secrets = append(secrets, value, string(quoted[1:len(quoted)-1]), base64.StdEncoding.EncodeToString([]byte(value)))
	}
	sort.Slice(secrets, func(i, j int) bool { return len(secrets[i]) > len(secrets[j]) })
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, secret, "[redacted]")
	}
	return strings.ToValidUTF8(output.TruncateTail(text, 4096), "")
}
