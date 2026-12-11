package tests

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

func streamFixture(t *testing.T) (*memoryChats, *service.Hub, *service.Subscription) {
	t.Helper()
	store := newMemoryChats()
	if _, err := store.Create(t.Context(), chatservice.Meta{ID: "abcd"}); err != nil {
		t.Fatal(err)
	}
	h := service.NewHub(store)
	sub, err := h.Subscribe(t.Context(), "abcd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Close)
	<-sub.Events()
	return store, h, sub
}

func TestStreamCommitsBeforeBroadcast(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		store, h, sub := streamFixture(t)
		runCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		runID, _ := h.StartRun("abcd", cancel)
		<-sub.Events()
		text := chatservice.Event{Type: "assistant_text", Text: "one"}
		h.Emit("abcd", text)
		select {
		case e := <-sub.Events():
			if e.Text != "one" || e.Seq != 1 {
				t.Fatal(e)
			}
		default:
			t.Fatal("first chunk waited for a batch")
		}

		h.Emit("abcd", chatservice.Event{Type: "thinking", Text: "two"})
		select {
		case <-sub.Events():
			t.Fatal("uncommitted text was broadcast")
		default:
		}
		time.Sleep(20 * time.Millisecond)
		synctest.Wait()
		if e := receiveEvent(t, sub); e.Seq != 2 || e.Text != "two" {
			t.Fatal(e)
		}
		h.Emit("abcd", text)
		h.Emit("abcd", chatservice.Event{Type: "tool_use_start", Name: "read"})
		if a, b := receiveEvent(t, sub), receiveEvent(t, sub); a.Seq != 3 || a.Text != "one" || b.Seq != 4 || b.Name != "read" {
			t.Fatalf("tool crossed pending text: %v %v", a, b)
		}

		h.Emit("abcd", text)
		<-sub.Events()
		h.Emit("abcd", text)
		h.Emit("abcd", chatservice.Event{Type: "assistant_text", Raw: []byte("invalid JSON")})
		if h.PersistenceError("abcd") == nil || runCtx.Err() == nil {
			t.Fatal("a failed batch allowed the run to proceed")
		}
		if e := receiveEvent(t, sub); e.Type != "error" || e.Seq != 0 {
			t.Fatal("part of a failed batch reached the subscriber", e)
		}
		h.FinishRun("abcd", runID)
		events, err := store.ReadEvents(ctx, "abcd")
		if err != nil || len(events) != 5 || events[4].Seq != 5 {
			t.Fatalf("saved history after rollback: %v %v", events, err)
		}
	})
}

func TestStreamFlushesAtCapacityAndBeforeIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, h, sub := streamFixture(t)
		runID, _ := h.StartRun("abcd", func() {})
		<-sub.Events()
		text := chatservice.Event{Type: "assistant_text", Text: "piece"}
		h.Emit("abcd", text)
		<-sub.Events()
		for range run.StreamBatchSize {
			h.Emit("abcd", text)
		}
		if len(sub.Events()) != run.StreamBatchSize {
			t.Fatal("a full batch waited for the timer")
		}
		h.Emit("abcd", text)
		h.FinishRun("abcd", runID)
		for seq := 2; seq <= run.StreamBatchSize+2; seq++ {
			if e := receiveEvent(t, sub); e.Seq != int64(seq) || e.Text != text.Text {
				t.Fatalf("expected committed text at %d, got %v", seq, e)
			}
		}
		if e := receiveEvent(t, sub); e.Type != "sync" || e.Running {
			t.Fatal("expected idle after the last text", e)
		}
	})
}
