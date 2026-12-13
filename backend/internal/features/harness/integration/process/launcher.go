// Package process starts the harness CLIs' login commands on this host.
package process

import (
	"context"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// Launcher starts login commands from the server's environment. It implements
// auth.Launcher.
type Launcher struct {
	environ func() []string
}

// terminal is a command running on a pseudo-terminal.
type terminal struct {
	*os.File
	cmd *exec.Cmd
}

var _ auth.Launcher = (*Launcher)(nil)

// New returns a Launcher whose commands start from the environment environ
// returns: the server's, read once at startup, or os.Environ in tests that
// change it.
func New(environ func() []string) *Launcher {
	return &Launcher{environ: environ}
}

// Installed reports whether command can be found on the PATH.
func (l *Launcher) Installed(command string) bool {
	_, err := exec.LookPath(command)
	return err == nil
}

// StartTerminal starts command on a pseudo-terminal and stops it when ctx ends.
func (l *Launcher) StartTerminal(ctx context.Context, command auth.Command) (auth.Terminal, error) {
	cmd := l.command(ctx, command)
	ptmx, err := pty.Start(cmd)
	if err != nil {
		return nil, err
	}
	return &terminal{File: ptmx, cmd: cmd}, nil
}

// Start starts command with its standard output and error sent to output, and
// stops it when ctx ends.
func (l *Launcher) Start(ctx context.Context, command auth.Command, output io.Writer) (auth.Process, error) {
	cmd := l.command(ctx, command)
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}

// command builds the process for command, giving it a copy of the server's
// environment as rewritten by command.Env.
func (l *Launcher) command(ctx context.Context, command auth.Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, command.Name, command.Args...)
	environ := append([]string(nil), l.environ()...)
	if command.Env != nil {
		environ = command.Env(environ)
	}
	cmd.Env = environ
	return cmd
}

// Wait waits for the command to exit and returns its exit error.
func (t *terminal) Wait() error {
	return t.cmd.Wait()
}
