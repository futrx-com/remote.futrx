package tests

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// runnerLineAdapter is an adapter for a fake CLI written in sh. It speaks lines:
// "session:<id>", "text:<text>", "done", and "fail:<message>". A one-way run
// writes the prompt and closes the input; a two-way run writes "turn
// <prompt>" and keeps the input open.
type runnerLineAdapter struct {
	twoWay bool
}

// runnerLineProtocol is runnerLineAdapter's per-process state.
type runnerLineProtocol struct {
	prompt string
	twoWay bool
}

// runnerRecorder collects a session's updates.
type runnerRecorder struct {
	mu      sync.Mutex
	updates []runner.Update
	seen    chan string
}

// Manifest returns a manifest whose turns may leave background jobs.
func (runnerLineAdapter) Manifest() adapter.Manifest {
	return adapter.Manifest{ID: "line", Features: adapter.Features{Turns: adapter.TurnFeatures{BackgroundJobs: true}}}
}

// Launch is not used: the tests build the command themselves.
func (runnerLineAdapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{}, nil
}

// NewProtocol returns the protocol state of one process.
func (a runnerLineAdapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &runnerLineProtocol{prompt: run.Message.Text(), twoWay: a.twoWay}
}

// ClassifyFailure recognizes a sign-in error on stderr.
func (runnerLineAdapter) ClassifyFailure(failure adapter.Failure) error {
	if strings.Contains(failure.Stderr, "please log in") {
		return adapter.ErrNotSignedIn
	}
	return nil
}

// Capabilities is not used.
func (runnerLineAdapter) Capabilities(context.Context, adapter.Login) (service.Capabilities, error) {
	return service.Capabilities{}, nil
}

// Start writes the first turn.
func (p *runnerLineProtocol) Start() (adapter.Output, error) {
	if p.twoWay {
		return adapter.Output{Writes: [][]byte{[]byte("turn " + p.prompt + "\n")}}, nil
	}
	return adapter.Output{Writes: [][]byte{[]byte(p.prompt + "\n")}, CloseInput: true}, nil
}

// Decode turns one line into an event.
func (p *runnerLineProtocol) Decode(line []byte) (adapter.Output, error) {
	kind, value, _ := strings.Cut(string(line), ":")
	var event adapter.Event
	switch kind {
	case "session":
		event = adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: value}
	case "text":
		event = adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: value}}
	case "done":
		event = adapter.Event{Kind: adapter.EventTurnCompleted}
	case "fail":
		event = adapter.Event{Kind: adapter.EventFailed, Message: value}
	default:
		return adapter.Output{}, errors.New("unknown line " + string(line))
	}
	return adapter.Output{Events: []adapter.Event{event}}, nil
}

// Send writes a two-way turn, and refuses everything else, so an interrupt
// falls back to a signal.
func (p *runnerLineProtocol) Send(input adapter.Input) (adapter.Output, error) {
	if p.twoWay && input.Kind == adapter.InputTurn {
		return adapter.Output{Writes: [][]byte{[]byte("turn " + input.Message.Text() + "\n")}}, nil
	}
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// runnerNewRecorder returns an empty runnerRecorder.
func runnerNewRecorder() *runnerRecorder {
	return &runnerRecorder{seen: make(chan string, 64)}
}

// record keeps update and announces its text, if any.
func (r *runnerRecorder) record(update runner.Update) {
	r.mu.Lock()
	r.updates = append(r.updates, update)
	r.mu.Unlock()
	if update.Event.Content != nil {
		r.seen <- update.Event.Content.Text
	}
}

// texts returns the text of every content update, in order.
func (r *runnerRecorder) texts() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var texts []string
	for _, update := range r.updates {
		if update.Event.Content != nil {
			texts = append(texts, update.Event.Content.Text)
		}
	}
	return texts
}

// runnerStartScript starts script as the CLI of a run whose first message is
// prompt.
func runnerStartScript(t *testing.T, ctx context.Context, harness adapter.RemoteHarnessAdapter, script, prompt string, record *runnerRecorder) *runner.Session {
	t.Helper()
	session, err := runner.Start(ctx, exec.Command("sh", "-c", script), harness, adapter.Run{Message: adapter.TextMessage(prompt)}, record.record)
	if err != nil {
		t.Fatalf("runner.Start() = %v", err)
	}
	return session
}

// TestSessionOneWayRun checks a CLI that reads its prompt and prints its
// answer: the prompt reaches stdin, every line is decoded, and the run
// completes.
func TestRunnerSessionOneWayRun(t *testing.T) {
	record := runnerNewRecorder()
	session := runnerStartScript(t, context.Background(), runnerLineAdapter{},
		`read prompt; echo "session:s1"; echo "text:you said $prompt"; echo done`, "hello", record)
	outcome, err := session.Wait()
	if err != nil || outcome.Result != adapter.ResultCompleted || outcome.SessionID != "s1" || outcome.Turns != 1 {
		t.Fatalf("Wait() = %+v, %v", outcome, err)
	}
	if got := record.texts(); !slices.Equal(got, []string{"you said hello"}) {
		t.Fatalf("texts = %q", got)
	}
}

// TestSessionTwoWayRunClosesWhenSettled checks a CLI that keeps reading
// requests: once the turn completes, the session closes its input and the CLI
// exits by itself.
func TestRunnerSessionTwoWayRunClosesWhenSettled(t *testing.T) {
	record := runnerNewRecorder()
	session := runnerStartScript(t, context.Background(), runnerLineAdapter{twoWay: true},
		`while read cmd arg; do if [ "$cmd" = turn ]; then echo "text:$arg"; echo done; fi; done`, "first", record)
	done := make(chan struct{})
	go func() { _, _ = session.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		session.Stop()
		t.Fatal("the session did not close the CLI's input once the turn completed")
	}
	outcome, err := session.Wait()
	if err != nil || outcome.Result != adapter.ResultCompleted || outcome.Turns != 1 {
		t.Fatalf("Wait() = %+v, %v", outcome, err)
	}
	if err := session.Send(adapter.Input{Kind: adapter.InputTurn, Message: adapter.TextMessage("late")}); !errors.Is(err, adapter.ErrSessionClosed) {
		t.Fatalf("Send() after exit = %v, want ErrSessionClosed", err)
	}
}

// TestSessionClassifiesFailures checks that a CLI dying mid-turn fails with
// ErrTurnIncomplete, joined with the adapter's reading of its stderr.
func TestRunnerSessionClassifiesFailures(t *testing.T) {
	record := runnerNewRecorder()
	session := runnerStartScript(t, context.Background(), runnerLineAdapter{},
		`read prompt; echo "text:starting"; echo "error: please log in" >&2; exit 1`, "hello", record)
	outcome, err := session.Wait()
	if outcome.Result != adapter.ResultFailed || !outcome.Started {
		t.Fatalf("outcome = %+v", outcome)
	}
	if !errors.Is(err, adapter.ErrNotSignedIn) || !errors.Is(err, adapter.ErrTurnIncomplete) {
		t.Fatalf("Wait() error = %v, want ErrNotSignedIn and ErrTurnIncomplete", err)
	}
}

// TestSessionInterruptsWithASignal checks that an interrupt the protocol
// cannot send reaches the process group as SIGINT, and the run ends
// interrupted.
func TestRunnerSessionInterruptsWithASignal(t *testing.T) {
	record := runnerNewRecorder()
	session := runnerStartScript(t, context.Background(), runnerLineAdapter{},
		`trap 'exit 130' INT; read prompt; echo "text:working"; sleep 10 >/dev/null 2>&1 & wait`, "hello", record)
	select {
	case <-record.seen:
	case <-time.After(5 * time.Second):
		session.Stop()
		t.Fatal("the CLI never started its turn")
	}
	if err := session.Send(adapter.Input{Kind: adapter.InputInterrupt}); err != nil {
		t.Fatalf("Send(interrupt) = %v", err)
	}
	outcome, err := session.Wait()
	if err != nil || outcome.Result != adapter.ResultInterrupted {
		t.Fatalf("Wait() = %+v, %v; want interrupted", outcome, err)
	}
}

// TestSessionStopsWhenContextEnds checks that cancelling the context kills
// the process group, and the unfinished turn fails.
func TestRunnerSessionStopsWhenContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	record := runnerNewRecorder()
	session := runnerStartScript(t, ctx, runnerLineAdapter{}, `read prompt; echo "text:working"; sleep 10`, "hello", record)
	<-record.seen
	cancel()
	outcome, err := session.Wait()
	if outcome.Result != adapter.ResultFailed || !errors.Is(err, adapter.ErrTurnIncomplete) {
		t.Fatalf("Wait() = %+v, %v; want a failed, incomplete turn", outcome, err)
	}
}

// TestRunnerSessionWaitsForResumedWork exercises a one-way CLI that keeps
// working after its first result, then lingers after its final result.
func TestRunnerSessionWaitsForResumedWork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	record := runnerNewRecorder()
	script := `read prompt
echo done
echo text:working
sleep 0.5
echo text:answer
echo done
exec sleep 60`
	session, err := runner.Start(ctx, exec.Command("sh", "-c", script), runnerLineAdapter{},
		adapter.Run{Message: adapter.TextMessage("hi")}, record.record, runner.WithExitGrace(150*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := session.Wait()
	if err != nil || outcome.Result != adapter.ResultCompleted || outcome.Turns != 2 || ctx.Err() != nil {
		t.Fatalf("Wait() = %+v, %v, context = %v", outcome, err, ctx.Err())
	}
	if got := record.texts(); !slices.Equal(got, []string{"working", "answer"}) {
		t.Fatalf("texts = %q", got)
	}
}
