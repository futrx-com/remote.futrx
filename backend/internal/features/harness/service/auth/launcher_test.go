package auth

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
)

// testLauncher starts login commands from the test's current environment. The
// feature's process launcher imports this package, so tests here cannot use it.
type testLauncher struct{}

// testTerminal is a test command running on a pseudo-terminal.
type testTerminal struct {
	*os.File
	cmd *exec.Cmd
}

func (testLauncher) Installed(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

func (l testLauncher) StartTerminal(ctx context.Context, command Command) (Terminal, error) {
	cmd := l.command(ctx, command)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}
	return &testTerminal{File: ptmx, cmd: cmd}, nil
}

func (l testLauncher) Start(ctx context.Context, command Command, output io.Writer) (Process, error) {
	cmd := l.command(ctx, command)
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

func (testLauncher) command(ctx context.Context, command Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, command.Name, command.Args...)
	cmd.Env = os.Environ()
	if command.Env != nil {
		cmd.Env = command.Env(cmd.Env)
	}
	return cmd
}

func (t *testTerminal) Wait() error { return t.cmd.Wait() }
