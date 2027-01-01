// Package process runs other programs for a limited time, without the app's own environment.
package process

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const keep = 64 << 10 // How much of the error output is kept.

// ErrTooLong means the program was stopped because its time was over.
var ErrTooLong = errors.New("took too long")

// Options say what to run.
type Options struct {
	Program string
	Args    []string
	Folder  string
	Env     []string // Added to a small standard environment, as NAME=value.
	Input   io.Reader
	Output  io.Writer // Optional: gets the output while it runs.
	Limit   time.Duration
}

// Failed is what a program said when it did not end well.
type Failed struct {
	Program string
	Code    int
	Errors  string
}

func (f *Failed) Error() string {
	return fmt.Sprintf("%s ended with %d: %s", f.Program, f.Code, strings.TrimSpace(f.Errors))
}

type tail struct{ text []byte }

func (t *tail) Write(part []byte) (int, error) {
	t.text = append(t.text, part...)
	t.text = t.text[max(0, len(t.text)-keep):]
	return len(part), nil
}

// Run waits until the program ends. When the time is over or ctx ends, it and everything it started is stopped.
func Run(ctx context.Context, options Options) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, options.Limit)
	defer cancel()
	command := exec.CommandContext(limited, options.Program, options.Args...)
	command.Dir = options.Folder
	command.Env = append([]string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + os.TempDir(), "LANG=C.UTF-8"}, options.Env...)
	command.Stdin = options.Input
	var output bytes.Buffer
	command.Stdout = &output
	if options.Output != nil {
		command.Stdout = options.Output
	}
	problems := &tail{}
	command.Stderr = problems
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = 5 * time.Second
	err := command.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return output.Bytes(), nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case limited.Err() != nil:
		return nil, ErrTooLong
	case errors.As(err, &exit):
		return output.Bytes(), &Failed{options.Program, exit.ExitCode(), string(problems.text)}
	}
	return nil, err
}

// Self runs one of this app's own commands in a second copy, so its memory is given back when it ends.
// Data is the app's data folder, config.DataPath.
func Self(ctx context.Context, limit time.Duration, data string, args ...string) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	folder, err := os.Getwd()
	if err != nil {
		return err
	}
	_, err = Run(ctx, Options{Program: program, Args: args, Folder: folder, Env: []string{"APP_DATA=" + data}, Limit: limit})
	return err
}
