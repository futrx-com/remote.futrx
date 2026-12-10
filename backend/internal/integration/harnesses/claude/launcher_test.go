package claude

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"

	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// testLauncher starts login commands from the test's current environment, so
// t.Setenv reaches the fake CLI. It stands in for the feature's process
// launcher, which this legacy package may not import.
type testLauncher struct{}

// testTerminal is a fake CLI running on a pseudo-terminal.
type testTerminal struct {
	*os.File
	cmd *exec.Cmd
}

func (testLauncher) Installed(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func (l testLauncher) StartTerminal(ctx context.Context, command harnessauth.Command) (harnessauth.Terminal, error) {
	cmd := l.command(ctx, command)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}
	return &testTerminal{File: ptmx, cmd: cmd}, nil
}

func (l testLauncher) Start(ctx context.Context, command harnessauth.Command, output io.Writer) (harnessauth.Process, error) {
	cmd := l.command(ctx, command)
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func (testLauncher) command(ctx context.Context, command harnessauth.Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, command.Name, command.Args...)
	cmd.Env = os.Environ()
	if command.Env != nil {
		cmd.Env = command.Env(cmd.Env)
	}
	return cmd
}

func (t *testTerminal) Wait() error { return t.cmd.Wait() }
