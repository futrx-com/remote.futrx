package prompt

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

func TestQueueRetriesAdmissionButDoesNotReplayAnAdmittedFailure(t *testing.T) {
	const id = chat.ID("abcdef01")
	const owner = "queue-test@example.com"
	var attempts atomic.Int32
	started := make(chan string, 2)
	done := make(chan RunResult, 1)
	q := NewQueue(func(chat.ID) bool { return false }, func(input StartInput) (RunHandle, error) {
		if attempts.Add(1) == 1 {
			return RunHandle{}, ErrSetupRepairRunning
		}
		if !input.BeforeStart() {
			return RunHandle{}, ErrQueuedPromptInvalidated
		}
		started <- input.Prompt
		return RunHandle{Done: done}, nil
	}, func(chat.ID) {})
	input := StartInput{ChatID: id, Prompt: "retry this once", Actor: Actor{Email: owner}}
	if err := q.Add("client", input); err != nil {
		t.Fatal(err)
	}
	select {
	case text := <-started:
		if text != input.Prompt {
			t.Fatalf("wrong prompt: %q", text)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("temporary setup admission failure was not retried")
	}
	done <- RunResult{Err: errors.New("provider failed after admission")}
	close(done)
	deadline := time.Now().Add(time.Second)
	for {
		snapshot := q.Snapshot(id, owner)
		if len(snapshot.Prompts) == 1 && snapshot.Prompts[0].Failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("runtime failure disappeared: %+v", snapshot)
		}
		time.Sleep(time.Millisecond)
	}
	if err := q.Add("client", input); err != nil {
		t.Fatal(err)
	}
	q.RunFinished(id, false)
	select {
	case text := <-started:
		t.Fatalf("a possibly-delivered prompt was replayed: %q", text)
	case <-time.After(30 * time.Millisecond):
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d; want 2", got)
	}
}
