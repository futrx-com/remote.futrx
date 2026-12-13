package tests

import (
	"context"
	"io"
	"os"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// authScriptedLauncher is an in-memory auth.Launcher for tests that need a
// login in a given state without running a CLI. Every command it starts
// prints output and then keeps running until its context ends or stop
// closes.
type authScriptedLauncher struct {
	output string
	stop   <-chan struct{}
}

// authScriptedTerminal is a command authScriptedLauncher started on a
// pseudo-terminal. Reads return the scripted output and end once the command
// exits; writes are discarded.
type authScriptedTerminal struct {
	*io.PipeReader
	exited <-chan struct{}
}

// authScriptedProcess is a command authScriptedLauncher started without a
// terminal.
type authScriptedProcess struct {
	exited <-chan struct{}
}

// authTestLauncher returns the feature's process launcher, which starts login
// commands from the test's current environment.
func authTestLauncher() auth.Launcher {
	return process.New(os.Environ)
}

func (authScriptedLauncher) Installed(string) bool { return true }

func (l authScriptedLauncher) StartTerminal(ctx context.Context, _ auth.Command) (auth.Terminal, error) {
	reader, writer := io.Pipe()
	exited := l.run(ctx, writer)
	go func() {
		<-exited
		_ = writer.Close()
	}()
	return &authScriptedTerminal{PipeReader: reader, exited: exited}, nil
}

func (l authScriptedLauncher) Start(ctx context.Context, _ auth.Command, output io.Writer) (auth.Process, error) {
	return &authScriptedProcess{exited: l.run(ctx, output)}, nil
}

// run writes the scripted output to output and returns a channel that closes
// when the command exits: once ctx ends or stop closes.
func (l authScriptedLauncher) run(ctx context.Context, output io.Writer) <-chan struct{} {
	exited := make(chan struct{})
	go func() {
		_, _ = io.WriteString(output, l.output)
	}()
	go func() {
		defer close(exited)
		select {
		case <-ctx.Done():
		case <-l.stop:
		}
	}()
	return exited
}

func (t *authScriptedTerminal) Write(p []byte) (int, error) { return len(p), nil }

func (t *authScriptedTerminal) Wait() error {
	<-t.exited
	return nil
}

func (p *authScriptedProcess) Wait() error {
	<-p.exited
	return nil
}
