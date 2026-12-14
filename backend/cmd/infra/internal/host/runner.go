// Package host runs the host commands the infra tool drives (apt, systemctl,
// lxc, iptables, git, go, npm, ...) behind one seam, so every convergence
// step can be tested with a scripted fake instead of a real server.
package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Command is one process to run.
type Command struct {
	// Name is the executable, looked up on PATH.
	Name string
	// Args are the arguments after Name.
	Args []string
	// Dir is the working directory; empty means the current one.
	Dir string
	// Env holds extra KEY=VALUE entries appended to the inherited environment.
	Env []string
	// Stdin feeds the process; nil means no input.
	Stdin io.Reader
	// Stderr, when set, also receives the complete standard error as it is
	// written, for callers that must scan more than an ExitError's tail.
	Stderr io.Writer
}

// Runner starts host commands. Exec is the real implementation and
// hosttest.Runner the scripted fake.
type Runner interface {
	// Run streams the command's output to the console and returns its exit
	// error.
	Run(ctx context.Context, c Command) error
	// Output returns the command's standard output. On failure the error
	// carries the tail of its standard error.
	Output(ctx context.Context, c Command) (string, error)
	// LookPath reports where an executable is on PATH.
	LookPath(name string) (string, error)
}

// ExitError is a command that ran and exited non-zero.
type ExitError struct {
	// Command is the command line that failed.
	Command string
	// Code is the exit status.
	Code int
	// Stderr is the tail of the captured standard error, if any.
	Stderr string
}

// Exec runs real processes.
type Exec struct {
	// Stdout receives streamed output; nil means os.Stdout.
	Stdout io.Writer
	// Stderr receives streamed errors; nil means os.Stderr.
	Stderr io.Writer
}

// stderrTailBytes bounds how much captured standard error an ExitError keeps.
const stderrTailBytes = 4096

// Cmd builds a Command.
func Cmd(name string, args ...string) Command {
	return Command{Name: name, Args: args}
}

// Exit returns the exit status of err when it is an ExitError, or -1 when err
// is some other failure, or 0 when err is nil.
func Exit(err error) int {
	if err == nil {
		return 0
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	return -1
}

// Run streams the command's output to e.Stdout and e.Stderr.
func (e Exec) Run(ctx context.Context, c Command) error {
	cmd := e.command(ctx, c)
	cmd.Stdout = writerOr(e.Stdout, os.Stdout)
	cmd.Stderr = c.stderr(writerOr(e.Stderr, os.Stderr))
	return wrap(c, cmd.Run(), "")
}

// Output captures standard output and keeps standard error for the error.
func (e Exec) Output(ctx context.Context, c Command) (string, error) {
	cmd := e.command(ctx, c)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = c.stderr(&stderr)
	err := cmd.Run()
	return stdout.String(), wrap(c, err, tail(stderr.String()))
}

// LookPath reports where name is on PATH.
func (Exec) LookPath(name string) (string, error) {
	return exec.LookPath(name)
}

// command builds the exec.Cmd for c.
func (Exec) command(ctx context.Context, c Command) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Name, c.Args...)
	cmd.Dir = c.Dir
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	cmd.Stdin = c.Stdin
	return cmd
}

// In returns c with its working directory set to dir.
func (c Command) In(dir string) Command {
	c.Dir = dir
	return c
}

// WithEnv returns c with extra KEY=VALUE environment entries.
func (c Command) WithEnv(entries ...string) Command {
	c.Env = append(append([]string(nil), c.Env...), entries...)
	return c
}

// WithStdin returns c reading its standard input from r.
func (c Command) WithStdin(r io.Reader) Command {
	c.Stdin = r
	return c
}

// WithStderr returns c copying its complete standard error to w as well.
func (c Command) WithStderr(w io.Writer) Command {
	c.Stderr = w
	return c
}

// String renders the command line for logs and fakes.
func (c Command) String() string {
	return strings.Join(append([]string{c.Name}, c.Args...), " ")
}

// stderr returns the writer the process's standard error goes to: own, and
// c.Stderr too when it is set.
func (c Command) stderr(own io.Writer) io.Writer {
	if c.Stderr == nil {
		return own
	}
	return io.MultiWriter(own, c.Stderr)
}

// Error describes the failed command and its standard error.
func (e *ExitError) Error() string {
	message := fmt.Sprintf("%s: exit status %d", e.Command, e.Code)
	if e.Stderr != "" {
		message += ": " + e.Stderr
	}
	return message
}

// wrap turns an exec error into an ExitError naming the command.
func wrap(c Command, err error, stderr string) error {
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return &ExitError{Command: c.String(), Code: exit.ExitCode(), Stderr: stderr}
	}
	return fmt.Errorf("%s: %w", c.String(), err)
}

// tail keeps the trimmed end of s, where a command reports its failure.
func tail(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > stderrTailBytes {
		s = s[len(s)-stderrTailBytes:]
	}
	return s
}

// writerOr returns w, or fallback when w is nil.
func writerOr(w, fallback io.Writer) io.Writer {
	if w == nil {
		return fallback
	}
	return w
}
