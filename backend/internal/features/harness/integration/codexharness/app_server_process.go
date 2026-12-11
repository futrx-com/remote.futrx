package codexharness

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os/exec"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// appServerScanResult is one item read from the app server's stdout: a
// decoded envelope, or the read error that ended the stream.
type appServerScanResult struct {
	envelope appServerEnvelope
	err      error
}

// appServerProcess owns the pipes and lifecycle of one app-server child. The
// run state machine consumes decoded envelopes without managing OS resources.
type appServerProcess struct {
	cmd           *exec.Cmd
	provider      service.ProviderID
	providerLabel string
	logID         string

	stdin      io.WriteCloser
	encoder    *json.Encoder
	stdout     *bufio.Reader
	stderrDone chan string
}

// newAppServerProcess wraps an unstarted app-server command. provider and
// logID prefix its log lines, and providerLabel names the provider in errors.
func newAppServerProcess(
	cmd *exec.Cmd,
	provider service.ProviderID,
	providerLabel string,
	logID string,
) *appServerProcess {
	return &appServerProcess{
		cmd:           cmd,
		provider:      provider,
		providerLabel: providerLabel,
		logID:         logID,
	}
}

// start opens the stdin, stdout, and stderr pipes, spawns the command, and
// starts a goroutine that logs and captures stderr.
func (process *appServerProcess) start() error {
	stdin, err := process.cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := process.cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := process.cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := process.cmd.Start(); err != nil {
		return fmt.Errorf("spawn %s app-server: %w", process.providerLabel, err)
	}

	process.stdin = stdin
	process.encoder = json.NewEncoder(stdin)
	process.stdout = bufio.NewReader(stdout)
	process.stderrDone = make(chan string, 1)
	go captureAppServerStderr(stderr, process.provider, process.logID, process.stderrDone)
	return nil
}

// write sends message to the app server as one JSON line on stdin.
func (process *appServerProcess) write(message any) error {
	return process.encoder.Encode(message)
}

// scan reads newline-delimited JSON-RPC envelopes from stdout and delivers
// them on results until EOF, a read error (delivered as an error result), or
// the closing of stop. Blank lines are skipped, and unparseable lines are
// logged and skipped. It closes results when it returns and is meant to run in
// its own goroutine.
func (process *appServerProcess) scan(results chan<- appServerScanResult, stop <-chan struct{}) {
	defer close(results)
	for {
		line, err := process.stdout.ReadBytes('\n')
		if err == io.EOF && len(line) == 0 {
			return
		}
		if err != nil && err != io.EOF {
			select {
			case results <- appServerScanResult{err: fmt.Errorf("%s app-server stdout: %w", process.providerLabel, err)}:
			case <-stop:
			}
			return
		}
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var envelope appServerEnvelope
		if parseErr := json.Unmarshal(line, &envelope); parseErr != nil {
			log.Printf("%s[%s] app-server parse: %v", process.provider, process.logID, parseErr)
			continue
		}
		select {
		case results <- appServerScanResult{envelope: envelope}:
		case <-stop:
			return
		}
	}
}

// closeInput closes the app server's stdin, which tells it to finish its
// in-flight requests and exit. A close error is ignored.
func (process *appServerProcess) closeInput() {
	_ = process.stdin.Close()
}

// kill force-kills the app server if it was started, ignoring any error.
func (process *appServerProcess) kill() {
	if process.cmd.Process != nil {
		_ = process.cmd.Process.Kill()
	}
}

// wait blocks until the app server exits and its stderr has been read to the
// end, then returns the exit error and the captured stderr text.
func (process *appServerProcess) wait() (error, string) {
	waitErr := process.cmd.Wait()
	return waitErr, <-process.stderrDone
}

// abort kills the app server and reaps it, discarding its exit status and
// stderr.
func (process *appServerProcess) abort() {
	process.kill()
	_, _ = process.wait()
}

// captureAppServerStderr logs every stderr line under provider and logID,
// keeps about the first CodexHarnessStderrCaptureLimit bytes, and sends that
// text on done once stderr closes.
func captureAppServerStderr(reader io.Reader, provider service.ProviderID, logID string, done chan<- string) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(
		make([]byte, CodexHarnessStderrInitialBufferSize),
		CodexHarnessStderrMaxBufferSize,
	)
	var captured strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		log.Printf("%s[%s] stderr: %s", provider, logID, line)
		if captured.Len() < CodexHarnessStderrCaptureLimit {
			captured.WriteString(line)
			captured.WriteByte('\n')
		}
	}
	done <- captured.String()
}
