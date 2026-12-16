// Package runner runs harness CLIs through their adapters. Each Session
// drives one protocol over a dedicated process or a routed connection.
// A Machine lets adapters run their CLI and read its files outside a run.
package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Session closes its input when its foreground and background work ends.
// Its methods are safe to call from any goroutine.
type Session struct {
	harness   adapter.RemoteHarnessAdapter
	run       adapter.Run
	protocol  adapter.Protocol
	lifecycle *adapter.Lifecycle
	cmd       *exec.Cmd
	client    *processClient
	input     *stdinWriter
	report    func(Update)
	stderr    *tailBuffer
	done      chan struct{}

	mu          sync.Mutex
	inputClosed bool
	// exitTimer stops a CLI that has not exited exitGrace after its run
	// settled with its input closed; settledKill records that it did.
	exitTimer   *time.Timer
	settledKill bool
	exitGrace   time.Duration
	failure     *adapter.Event
	failed      *adapter.Failure
	outcome     adapter.Outcome
	err         error
}

// Update is what a Session reports for each decoded event: the event and
// the state change it caused. Err is set when the Protocol could not decode
// a line (Event is then empty) or the Lifecycle refused the event, which was
// then not applied.
type Update struct {
	Event      adapter.Event
	Transition adapter.Transition
	Err        error
}

// StartOption changes how Start runs a session.
type StartOption func(*Session)

// stdinWriter writes to the CLI's stdin from its own goroutine, in order,
// so a CLI that stops reading never blocks the loop reading its output.
type stdinWriter struct {
	pipe    io.WriteCloser
	mu      sync.Mutex
	wake    *sync.Cond
	queue   [][]byte
	closing bool
	stopped bool
}

// tailBuffer keeps the last limit bytes written to it.
type tailBuffer struct {
	mu    sync.Mutex
	data  []byte
	limit int
}

// Start starts cmd, which must be the adapter's launch command for run, in
// a process group of its own, and drives it with the adapter's Protocol. The
// first turn, run.Message, counts as sent once the Protocol's Start output
// is written. report receives every decoded event from the session's reading
// goroutine and must not call Send itself. When ctx ends, a Protocol that
// sends interrupts gets one and interruptGrace to end the turn and exit,
// as cmd must not be bound to ctx itself; then, or at once for any other,
// the process group is stopped.
func Start(ctx context.Context, cmd *exec.Cmd, harness adapter.RemoteHarnessAdapter, run adapter.Run, report func(Update), options ...StartOption) (*Session, error) {
	s := &Session{
		exitGrace: exitGrace,
		harness:   harness,
		run:       run,
		protocol:  harness.NewProtocol(run),
		lifecycle: adapter.NewLifecycle(harness.Manifest().Features.Turns),
		cmd:       cmd,
		report:    report,
		stderr:    &tailBuffer{limit: stderrTailBytes},
		done:      make(chan struct{}),
	}
	for _, option := range options {
		option(s)
	}
	var stream io.Reader
	if s.client != nil {
		s.input = newStdinWriter(s.client)
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if cmd.WaitDelay == 0 {
			// A background child holding stderr must not keep Wait from
			// returning once the CLI itself has exited.
			cmd.WaitDelay = converseGrace
		}
		pipe, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		cmd.Stderr = s.stderr
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("start %s: %w", harness.Manifest().ID, err)
		}
		s.input = newStdinWriter(pipe)
		stream = stdout
	}
	go s.input.run()

	s.mu.Lock()
	output, err := s.protocol.Start()
	if err == nil {
		err = s.lifecycle.Sent(adapter.Input{Kind: adapter.InputTurn, Message: run.Message})
	}
	if err != nil {
		s.mu.Unlock()
		s.Stop()
		s.input.stop()
		if s.client == nil {
			_ = cmd.Wait()
		}
		return nil, err
	}
	s.apply(output)
	s.mu.Unlock()

	go s.read(stream)
	if poller, ok := s.protocol.(adapter.JobPoller); ok {
		go s.pollJobs(poller)
	}
	go func() {
		select {
		case <-ctx.Done():
			s.stop()
		case <-s.done:
		}
	}()
	return s, nil
}

// WithExitGrace gives a CLI grace, in place of exitGrace, to exit after its
// run settled with its input closed.
func WithExitGrace(grace time.Duration) StartOption {
	return func(s *Session) { s.exitGrace = grace }
}

// Done is closed once the process has exited and the outcome is known.
func (s *Session) Done() <-chan struct{} {
	return s.done
}

// Send hands input to the CLI after the Lifecycle allows it. An interrupt
// the Protocol cannot send, or sent after the input closed, interrupts the
// process group with SIGINT instead. Other input after the input closed
// returns adapter.ErrSessionClosed.
func (s *Session) Send(input adapter.Input) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.lifecycle.Allow(input); err != nil {
		return err
	}
	if s.inputClosed {
		if input.Kind != adapter.InputInterrupt {
			return adapter.ErrSessionClosed
		}
		return s.signalInterrupt(input)
	}
	output, err := s.protocol.Send(input)
	if errors.Is(err, adapter.ErrInputUnsupported) && input.Kind == adapter.InputInterrupt {
		return s.signalInterrupt(input)
	}
	if err != nil {
		return err
	}
	// Recorded before the output's events, such as the resolution of the
	// interaction an answer closes; Allow passed above, so it cannot fail.
	sentErr := s.lifecycle.Sent(input)
	s.apply(output)
	return sentErr
}

// stop ends the run when its context ends: a Protocol that sends
// interrupts interrupts the turn in progress and the process has
// interruptGrace to exit; otherwise, or then, the process group is killed.
func (s *Session) stop() {
	if s.interrupt() {
		select {
		case <-s.done:
			return
		case <-time.After(interruptGrace):
		}
	}
	s.Stop()
}

// interrupt asks the Protocol to interrupt the turn in progress and
// reports whether it did. A Protocol that sends no interrupts, a run with
// no turn, and a closed input are not interrupted this way.
func (s *Session) interrupt() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	input := adapter.Input{Kind: adapter.InputInterrupt}
	if s.inputClosed || s.lifecycle.Allow(input) != nil {
		return false
	}
	output, err := s.protocol.Send(input)
	if err != nil {
		return false
	}
	_ = s.lifecycle.Sent(input)
	s.apply(output)
	return true
}

// Stop detaches a shared connection or kills the dedicated process group.
func (s *Session) Stop() {
	if s.client != nil {
		_ = s.client.Close()
		return
	}
	if s.cmd.Process != nil {
		_ = syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
	}
}

// Wait blocks until the process exits and returns how the run ended. For a
// failed run, the error joins the adapter's classification of the failure,
// when it recognized one, with the Lifecycle's reason.
func (s *Session) Wait() (adapter.Outcome, error) {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outcome, s.err
}

// Failure blocks until the process exits and returns what was known of the
// run when it failed, as ClassifyFailure saw it, and whether it failed.
func (s *Session) Failure() (adapter.Failure, bool) {
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed == nil {
		return adapter.Failure{}, false
	}
	return *s.failed, true
}

// read feeds every stdout line to the Protocol until the output ends, lets
// a Finisher report what it held, then reaps the process and records the
// outcome.
func (s *Session) read(stdout io.Reader) {
	var waitErr error
	if s.client != nil {
		for line := range s.client.inbox {
			s.decode(trimNewline(line))
		}
		waitErr = s.client.err
	} else {
		reader := bufio.NewReaderSize(stdout, 64<<10)
		for {
			line, err := reader.ReadBytes('\n')
			switch {
			case len(line) > maxLineBytes:
				s.report(Update{Err: ErrLineTooLong})
			case len(line) > 0:
				s.decode(trimNewline(line))
			}
			if err != nil {
				break
			}
		}
	}
	if finisher, ok := s.protocol.(adapter.Finisher); ok {
		s.mu.Lock()
		output := finisher.Finish()
		output.Writes, output.CloseInput = nil, false
		s.apply(output)
		s.mu.Unlock()
	}
	if s.client == nil {
		waitErr = s.cmd.Wait()
	}
	s.finish(waitErr)
}

// decode hands one line to the Protocol and applies what it returns, then
// closes the input when the run has nothing left to do.
func (s *Session) decode(line []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	output, err := s.protocol.Decode(line)
	if err != nil {
		s.report(Update{Err: err})
		return
	}
	s.apply(output)
	s.settle()
}

// pollJobs serializes read-only membership checks with Decode and Send.
func (s *Session) pollJobs(poller adapter.JobPoller) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-ticker.C:
			s.mu.Lock()
			if !s.inputClosed && s.lifecycle.State() == adapter.StateBackground {
				s.apply(poller.PollJobs())
				s.settle()
			}
			s.mu.Unlock()
		}
	}
}

// settle closes a session once all foreground and background work has ended.
func (s *Session) settle() {
	if s.lifecycle.Settled() && !s.inputClosed {
		s.inputClosed = true
		s.input.push(nil, true)
	}
	s.awaitExit()
}

// awaitExit gives a settled CLI with closed input one grace period to
// exit. New work cancels the timer, and the next idle period gets a fresh
// one. The caller holds s.mu.
func (s *Session) awaitExit() {
	if s.exitTimer != nil || !s.inputClosed || !s.lifecycle.Settled() {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(s.exitGrace, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		// Stop may race a callback already waiting for the lock, even
		// after a later turn has finished and armed a different timer.
		if s.exitTimer != timer || !s.lifecycle.Settled() {
			return
		}
		s.settledKill = true
		s.Stop()
	})
	s.exitTimer = timer
}

// cancelExit clears the pending shutdown while the caller holds s.mu.
func (s *Session) cancelExit() {
	if s.exitTimer != nil {
		s.exitTimer.Stop()
		s.exitTimer = nil
	}
}

// apply queues output's writes, closes the input when it asks, and applies
// its events to the Lifecycle, reporting each. The caller holds s.mu.
func (s *Session) apply(output adapter.Output) {
	if !s.inputClosed {
		s.input.push(output.Writes, output.CloseInput)
		s.inputClosed = output.CloseInput
	}
	for _, event := range output.Events {
		transition, err := s.lifecycle.Observe(event)
		if s.exitTimer != nil && !s.lifecycle.Settled() {
			s.cancelExit()
		}
		if err == nil && event.Kind == adapter.EventFailed {
			failure := event
			s.failure = &failure
		}
		s.report(Update{Event: event, Transition: transition, Err: err})
	}
}

// signalInterrupt sends SIGINT to the process group and records the
// interrupt. The caller holds s.mu.
func (s *Session) signalInterrupt(input adapter.Input) error {
	if s.client != nil {
		return adapter.ErrInputUnsupported
	}
	if err := syscall.Kill(-s.cmd.Process.Pid, syscall.SIGINT); err != nil {
		return err
	}
	return s.lifecycle.Sent(input)
}

// finish records how the process ended: it stops the writer and any
// descendant left in the group, closes the Lifecycle, and for a failed run
// asks the adapter to classify the failure. A CLI stopped for lingering
// after its run settled exited cleanly as far as the run is concerned.
func (s *Session) finish(waitErr error) {
	s.input.stop()
	s.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cancelExit()
	if s.settledKill {
		// The run had settled; stopping a CLI that lingered is no failure.
		waitErr = nil
	}
	outcome := s.lifecycle.Exited(waitErr)
	err := outcome.Err
	if outcome.Result == adapter.ResultFailed {
		failure := adapter.Failure{
			Run:      s.run,
			ExitCode: exitCode(waitErr),
			Stderr:   s.stderr.String(),
			Err:      waitErr,
			Event:    s.failure,
			Started:  outcome.Started,
		}
		if classified := s.harness.ClassifyFailure(failure); classified != nil {
			err = errors.Join(classified, outcome.Err)
		}
		s.failed = &failure
	}
	s.outcome, s.err = outcome, err
	close(s.done)
}

// newStdinWriter returns a writer for pipe; run it in its own goroutine.
func newStdinWriter(pipe io.WriteCloser) *stdinWriter {
	writer := &stdinWriter{pipe: pipe}
	writer.wake = sync.NewCond(&writer.mu)
	return writer
}

// push queues writes and, with closeAfter, closing the pipe after them.
func (w *stdinWriter) push(writes [][]byte, closeAfter bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.queue = append(w.queue, writes...)
	w.closing = w.closing || closeAfter
	w.wake.Signal()
}

// run writes queued data in order until the queue is closed and empty, a
// write fails, or stop is called, then closes the pipe.
func (w *stdinWriter) run() {
	defer func() { _ = w.pipe.Close() }()
	for {
		w.mu.Lock()
		for len(w.queue) == 0 && !w.closing && !w.stopped {
			w.wake.Wait()
		}
		if w.stopped || len(w.queue) == 0 {
			w.mu.Unlock()
			return
		}
		data := w.queue[0]
		w.queue = w.queue[1:]
		w.mu.Unlock()
		if _, err := w.pipe.Write(data); err != nil {
			return
		}
	}
}

// stop ends run after its current write.
func (w *stdinWriter) stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	w.wake.Broadcast()
}

// Write keeps the last limit bytes of everything written, and always
// reports the whole of data as written.
func (b *tailBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, data...)
	if len(b.data) > b.limit {
		b.data = b.data[len(b.data)-b.limit:]
	}
	return len(data), nil
}

// String returns the kept bytes.
func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

// exitCode returns the process's exit code: 0 for a clean exit, its code
// for a failed exit, and -1 when it did not exit on its own.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}
