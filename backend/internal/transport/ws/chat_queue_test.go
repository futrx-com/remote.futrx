package wstransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/service/audit"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/project"
	"github.com/futrx-com/remote.futrx.com/internal/service/prompt"
	"github.com/futrx-com/remote.futrx.com/internal/service/runhub"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
	"github.com/gorilla/websocket"
)

const queueChatID = chat.ID("abcdef12")
const queueOwner = "owner@example.com"
const queueOther = "other@example.com"

type queueAccess struct{ revoked atomic.Bool }

func (a *queueAccess) CallerAndAdmin(_ context.Context, r *http.Request) (string, bool, error) {
	email := r.Header.Get("X-Test-Actor")
	return email, true, nil
}
func (a *queueAccess) HasAccess(context.Context, project.ID, string) (bool, error) {
	return true, nil
}
func (a *queueAccess) QueuedPromptActor(_ context.Context, _ chat.ID, email string) (prompt.Actor, error) {
	if email == queueOwner && a.revoked.Load() {
		return prompt.Actor{}, chat.ErrProjectAccessDenied
	}
	return prompt.Actor{Email: email, IsAdmin: false}, nil
}

type queueRun struct {
	input prompt.StartInput
	id    uint64
}

type queuedSocketRunner struct {
	hub             *runhub.Hub
	started         chan queueRun
	beforeAdmission func(prompt.StartInput)
}

func (r *queuedSocketRunner) Start(in prompt.StartInput, _ func(chat.Event)) (prompt.RunHandle, error) {
	if r.beforeAdmission != nil {
		r.beforeAdmission(in)
	}
	condition := in.BeforeStart
	invalidated := false
	if condition != nil {
		condition = func() bool {
			invalidated = !in.BeforeStart()
			return !invalidated
		}
	}
	id, ok := r.hub.StartRunWhen(in.ChatID, func() {}, condition)
	if !ok {
		if invalidated {
			return prompt.RunHandle{}, prompt.ErrQueuedPromptInvalidated
		}
		return prompt.RunHandle{}, prompt.ErrPromptAlreadyRunning
	}
	r.started <- queueRun{input: in, id: id}
	return prompt.RunHandle{ID: id}, nil
}
func (r *queuedSocketRunner) CancelPrompt(_ context.Context, id chat.ID) bool {
	return r.hub.CancelRun(id)
}
func (r *queuedSocketRunner) RespondInteraction(chat.ID, harness.InteractionResponse) error {
	return nil
}

type queueSocketFixture struct {
	socket *ChatSocket
	server *httptest.Server
	runner *queuedSocketRunner
	access *queueAccess
	chats  *chat.Service
}

func newQueueSocketFixture(t *testing.T, before func(prompt.StartInput)) queueSocketFixture {
	t.Helper()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	_, err = store.Create(context.Background(), chat.Meta{ID: queueChatID, Title: "synthetic queue"})
	if err != nil {
		t.Fatal(err)
	}
	hub := runhub.New(store)
	runner := &queuedSocketRunner{hub: hub, started: make(chan queueRun, 16), beforeAdmission: before}
	access := &queueAccess{}
	socket := NewChatSocket(store, hub, runner).WithAccessChecker(access)
	server := httptest.NewServer(socket.Handle(websocket.Upgrader{}))
	t.Cleanup(server.Close)
	return queueSocketFixture{socket, server, runner, access, chat.New(store, nil, nil, hub)}
}

func (f queueSocketFixture) connect(t *testing.T, actor string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(f.server.URL, "http") + "/ws/chat/" + string(queueChatID)
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"X-Test-Actor": {actor}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (f queueSocketFixture) started(t *testing.T, text string) queueRun {
	t.Helper()
	select {
	case run := <-f.runner.started:
		if run.input.Prompt != text {
			t.Fatalf("started %q, want %q", run.input.Prompt, text)
		}
		return run
	case <-time.After(2 * time.Second):
		t.Fatalf("no run started for %q", text)
	}
	panic("unreachable")
}

func (f queueSocketFixture) noStart(t *testing.T) {
	t.Helper()
	select {
	case run := <-f.runner.started:
		t.Fatalf("unexpected run: %q", run.input.Prompt)
	case <-time.After(60 * time.Millisecond):
	}
}

func sendQueueSocket(t *testing.T, conn *websocket.Conn, messageType, id, text string) {
	t.Helper()
	err := conn.WriteJSON(map[string]string{
		"type": messageType, "clientId": id, "text": text,
		"userEmail": "spoofed@example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
}

func readQueueSocket(t *testing.T, conn *websocket.Conn, match func(chat.Event) bool) chat.Event {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	for {
		var ev chat.Event
		if err := conn.ReadJSON(&ev); err != nil {
			t.Fatal(err)
		}
		if match(ev) {
			return ev
		}
	}
}

func awaitQueueAck(t *testing.T, conn *websocket.Conn, id string) {
	t.Helper()
	readQueueSocket(t, conn, func(ev chat.Event) bool {
		var data struct {
			ClientID string `json:"clientId"`
		}
		if ev.Subtype != "queue_prompt_accepted" {
			return false
		}
		return json.Unmarshal(ev.Data, &data) == nil && data.ClientID == id
	})
}

func snapshot(t *testing.T, conn *websocket.Conn, match func(prompt.QueueSnapshot) bool) prompt.QueueSnapshot {
	t.Helper()
	var result prompt.QueueSnapshot
	readQueueSocket(t, conn, func(ev chat.Event) bool {
		return ev.Subtype == "prompt_queue" && json.Unmarshal(ev.Data, &result) == nil && match(result)
	})
	return result
}

func TestQueueSocketDispatchesFIFOWithNoClientAndDeduplicatesOnReconnect(t *testing.T) {
	f := newQueueSocketFixture(t, nil)
	conn := f.connect(t, queueOwner)
	sendQueueSocket(t, conn, "prompt", "", "initial")
	initial := f.started(t, "initial")
	for _, id := range []string{"one", "two", "one"} {
		sendQueueSocket(t, conn, "queue_prompt", id, id)
		awaitQueueAck(t, conn, id)
	}
	_ = conn.Close()
	f.runner.hub.FinishRun(queueChatID, initial.id)
	for _, text := range []string{"one", "two"} {
		run := f.started(t, text)
		if run.input.ParentContext.Err() != nil {
			t.Fatalf("prompt was tied to closed socket: %v", run.input.ParentContext.Err())
		}
		caller, ok := audit.CallerFrom(run.input.ParentContext)
		if !ok || caller.Actor.Email != queueOwner || caller.Actor.IsAdmin || run.input.Actor.Email != queueOwner || run.input.Actor.IsAdmin {
			t.Fatalf("incorrect deferred attribution: %+v / %+v", caller, run.input.Actor)
		}
		f.runner.hub.FinishRun(queueChatID, run.id)
	}
	conn = f.connect(t, queueOwner)
	replayed := snapshot(t, conn, func(s prompt.QueueSnapshot) bool { return len(s.Accepted) == 2 })
	if len(replayed.Prompts) != 0 {
		t.Fatalf("unexpected queue after reconnect: %+v", replayed.Prompts)
	}
	sendQueueSocket(t, conn, "queue_prompt", "one", "must not start")
	awaitQueueAck(t, conn, "one")
	f.noStart(t)
}

func TestQueueSocketHidesPendingTextAndRechecksRevokedAccess(t *testing.T) {
	f := newQueueSocketFixture(t, nil)
	conn := f.connect(t, queueOwner)
	sendQueueSocket(t, conn, "prompt", "", "initial")
	initial := f.started(t, "initial")
	sendQueueSocket(t, conn, "queue_prompt", "private", "owner-only synthetic text")
	awaitQueueAck(t, conn, "private")

	other := f.connect(t, queueOther)
	if got := snapshot(t, other, func(prompt.QueueSnapshot) bool { return true }); len(got.Prompts) != 0 || len(got.Accepted) != 0 {
		t.Fatalf("queue exposed another user's pending prompt: %+v", got)
	}
	sendQueueSocket(t, other, "remove_queued_prompt", "private", "")
	n := f.socket.queue.Snapshot(queueChatID, queueOwner)
	if len(n.Prompts) != 1 {
		t.Fatal("another user removed the prompt")
	}

	f.access.revoked.Store(true)
	f.runner.hub.FinishRun(queueChatID, initial.id)
	deadline := time.Now().Add(time.Second)
	for {
		n = f.socket.queue.Snapshot(queueChatID, queueOwner)
		if len(n.Prompts) == 1 && n.Prompts[0].Failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("revoked queue was not failed: %+v", n)
		}
		time.Sleep(time.Millisecond)
	}
	f.noStart(t)
}

func TestQueueSocketCannotStartASelectedPromptAfterCancelOrRewind(t *testing.T) {
	for _, action := range []string{"cancel", "rewind"} {
		t.Run(action, func(t *testing.T) {
			gateEnter, gateRelease := make(chan struct{}), make(chan struct{})
			var observed atomic.Bool
			f := newQueueSocketFixture(t, func(input prompt.StartInput) {
				if input.BeforeStart != nil && observed.CompareAndSwap(false, true) {
					close(gateEnter)
					<-gateRelease
				}
			})
			defer func() {
				select {
				case <-gateRelease:
				default:
					close(gateRelease)
				}
			}()
			conn := f.connect(t, queueOwner)
			sendQueueSocket(t, conn, "queue_prompt", "item", "first")
			awaitQueueAck(t, conn, "item")
			select {
			case <-gateEnter:
			case <-time.After(time.Second):
				t.Fatal("queue did not pick a prompt")
			}
			if action == "cancel" {
				sendQueueSocket(t, conn, "cancel", "", "")
				snapshot(t, conn, func(s prompt.QueueSnapshot) bool { return s.Paused })
			} else {
				err := f.runner.hub.MutateIdle(queueChatID, func() error {
					f.socket.queue.Rewind(queueChatID, queueOwner)
					return nil
				})
				if err != nil && !errors.Is(err, chat.ErrChatRunning) {
					t.Fatal(err)
				}
				if err != nil {
					t.Fatal("rewind raced ahead of the held admission")
				}
			}
			close(gateRelease)
			f.noStart(t)
			if action == "cancel" {
				sendQueueSocket(t, conn, "resume_prompt_queue", "", "")
				run := f.started(t, "first")
				f.runner.hub.FinishRun(queueChatID, run.id)
			}
		})
	}
}

func TestQueueSocketSharedRewindInvalidatesAnotherOwnersSelectedPrompt(t *testing.T) {
	gateEnter, gateRelease := make(chan struct{}), make(chan struct{})
	var observed atomic.Bool
	f := newQueueSocketFixture(t, func(input prompt.StartInput) {
		if input.BeforeStart != nil && observed.CompareAndSwap(false, true) {
			close(gateEnter)
			<-gateRelease
		}
	})
	defer func() {
		select {
		case <-gateRelease:
		default:
			close(gateRelease)
		}
	}()
	first := f.connect(t, queueOwner)
	other := f.connect(t, queueOther)
	sendQueueSocket(t, other, "queue_prompt", "foreign", "other actor's previous-branch prompt")
	awaitQueueAck(t, other, "foreign")
	select {
	case <-gateEnter:
	case <-time.After(time.Second):
		t.Fatal("queue did not select the other actor's prompt")
	}
	sendQueueSocket(t, first, "queue_prompt", "own", "rewinder's previous-branch prompt")
	awaitQueueAck(t, first, "own")

	_, err := f.chats.RewindThen(context.Background(), queueChatID, time.Now().UnixMilli(), func() {
		f.socket.queue.Rewind(queueChatID, queueOwner)
	})
	if err != nil {
		t.Fatal(err)
	}
	snapshot(t, other, func(s prompt.QueueSnapshot) bool {
		return len(s.Prompts) == 1 && s.Prompts[0].ID == "foreign" && s.Prompts[0].Stale
	})
	ownerView := f.socket.queue.Snapshot(queueChatID, queueOwner)
	if len(ownerView.Prompts) != 0 {
		t.Fatalf("rewinder retained previous-branch entries: %+v", ownerView)
	}
	close(gateRelease)
	f.noStart(t)
	// The stale item must not block prompts explicitly staged for the new branch.
	sendQueueSocket(t, other, "queue_prompt", "new", "new branch follow-up")
	awaitQueueAck(t, other, "new")
	run := f.started(t, "new branch follow-up")
	f.runner.hub.FinishRun(queueChatID, run.id)
}
