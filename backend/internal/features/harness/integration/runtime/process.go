package runtime

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// ProcessOptions configures RunProcess: the name and log ID in its log lines,
// the provider and conversation stamped on events it synthesizes, and the
// longest stdout and stderr lines it accepts (zero selects 16 MiB and 1 MiB).
type ProcessOptions struct {
	Name               string
	LogID              string
	Provider           service.ProviderID
	ConversationID     string
	StdoutMaxLineBytes int
	StderrMaxLineBytes int
}

// ProcessError is a failed CLI run: the cause (the process's exit error, or
// service.ErrRunFailed when the stream reported a failure) together with the
// stderr captured from the process.
type ProcessError struct {
	Err    error
	Stderr string
}

// Error returns the cause's message without the captured stderr.
func (e *ProcessError) Error() string { return e.Err.Error() }

// Unwrap returns the cause, so errors.Is sees service.ErrRunFailed or the
// exit error.
func (e *ProcessError) Unwrap() error { return e.Err }

// ErrorStderr returns the stderr captured by a *ProcessError in err's chain,
// or "" when there is none.
func ErrorStderr(err error) string {
	var processErr *ProcessError
	if errors.As(err, &processErr) {
		return processErr.Stderr
	}
	return ""
}

// TerminateOnCancel lets the native process exit on SIGTERM, including when
// LXD forwards the signal into a workspace.
func TerminateOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
}

// RunProcess starts cmd and blocks until it exits, passing each non-empty
// stdout line to parser and every resulting event to emit (nil discards them).
// Stderr is logged and its first 64 KiB kept. It returns nil when ctx was
// cancelled; otherwise it returns stream decode or read errors (a stdout read
// error also kills the process), or a *ProcessError with the stderr when the
// run reported a failure or the process exited unsuccessfully.
func RunProcess(
	ctx context.Context,
	cmd *exec.Cmd,
	parser service.LineParser,
	emit func(service.Event),
	opts ProcessOptions,
) error {
	if emit == nil {
		emit = func(service.Event) {}
	}
	if parser == nil {
		return errors.New("agent parser is required")
	}
	name := opts.Name
	if name == "" {
		name = "agent"
	}
	logID := opts.LogID
	if logID == "" {
		logID = opts.ConversationID
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("spawn %s: %w", name, err)
	}

	stderrDone := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		sc.Buffer(make([]byte, 0, 8192), maxBytes(opts.StderrMaxLineBytes, 1<<20))
		var captured strings.Builder
		for sc.Scan() {
			line := sc.Text()
			log.Printf("%s[%s] stderr: %s", name, logID, line)
			if captured.Len() < 64<<10 {
				captured.WriteString(line)
				captured.WriteByte('\n')
			}
		}
		stderrDone <- captured.String()
	}()

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), maxBytes(opts.StdoutMaxLineBytes, 16<<20))
	runFailed := false
	var streamErr error
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		events, err := parser.ParseLine(line)
		if err != nil {
			log.Printf("%s[%s] parse: %v line=%s", name, logID, err, truncate(string(line), 200))
			if streamErr == nil {
				streamErr = fmt.Errorf("%s stream decode: %w", name, err)
			}
			continue
		}
		for _, ev := range events {
			if ev.Type == service.EventRunFailed {
				runFailed = true
			}
			emit(ev)
		}
	}
	if err := sc.Err(); err != nil && ctx.Err() == nil {
		streamErr = errors.Join(streamErr, fmt.Errorf("%s stdout: %w", name, err))
		// Stop a producer whose stdout can no longer be drained; otherwise it
		// can block forever on the full pipe while we wait for stderr/exit.
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		emit(service.Event{
			T:              time.Now().UnixMilli(),
			Type:           service.EventError,
			Provider:       opts.Provider,
			ConversationID: opts.ConversationID,
			Message:        "stdout: " + err.Error(),
		})
	}

	// Drain stderr before Wait: Wait closes the pipes returned by StderrPipe,
	// which can truncate an in-flight read in the goroutine above.
	stderrText := <-stderrDone
	err = cmd.Wait()
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil
	}
	if streamErr != nil {
		return errors.Join(streamErr, err)
	}
	if runFailed {
		return &ProcessError{Err: service.ErrRunFailed, Stderr: stderrText}
	}
	if err != nil {
		return &ProcessError{Err: err, Stderr: stderrText}
	}
	return nil
}

// maxBytes returns value when it is positive and fallback otherwise.
func maxBytes(value, fallback int) int {
	if value > 0 {
		return value
	}
	return fallback
}

// truncate shortens s to n bytes for a log line, appending "..." when it cut
// anything.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
