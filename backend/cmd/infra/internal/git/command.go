package git

import (
	"context"
	"errors"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// command runs git through the host seam against one directory. Every
// invocation is non-interactive and every failure is returned as an *Error
// with credentials removed, so no caller can leak a token by logging it.
type command struct {
	// runner starts the git process.
	runner host.Runner
	// dir is passed to git as -C; empty runs git in the current directory,
	// which only clone does.
	dir string
}

// nonInteractive stops git from prompting for credentials on a terminal, so a
// missing or rejected token fails the command instead of hanging the
// installer.
const nonInteractive = "GIT_TERMINAL_PROMPT=0"

// output runs git with args and returns its trimmed standard output.
func (c command) output(ctx context.Context, args ...string) (string, error) {
	cmd := c.build(args)
	out, err := c.runner.Output(ctx, cmd)
	if err != nil {
		return "", c.fail(ctx, cmd, err)
	}
	return strings.TrimSpace(out), nil
}

// lines runs git with args and returns each non-empty line of its output.
func (c command) lines(ctx context.Context, args ...string) ([]string, error) {
	out, err := c.output(ctx, args...)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// build turns git arguments into a host command against c.dir.
func (c command) build(args []string) host.Command {
	if c.dir != "" {
		args = append([]string{"-C", c.dir}, args...)
	}
	return host.Cmd("git", args...).WithEnv(nonInteractive)
}

// fail converts a runner error into an *Error with credentials redacted. The
// original error is dropped rather than wrapped, because its text and its
// fields carry the unredacted command line.
func (c command) fail(ctx context.Context, cmd host.Command, err error) error {
	failure := &Error{Command: redact(cmd.String()), Code: -1, cause: ctx.Err()}
	var exit *host.ExitError
	if errors.As(err, &exit) {
		failure.Code = exit.Code
		failure.Detail = redact(exit.Stderr)
		return failure
	}
	// host.Exec prefixes non-exit failures with the command line, which
	// Command already holds.
	if inner := errors.Unwrap(err); inner != nil {
		err = inner
	}
	failure.Detail = redact(err.Error())
	return failure
}
