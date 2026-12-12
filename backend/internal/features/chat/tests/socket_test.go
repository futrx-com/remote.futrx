package tests

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/transport"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/gorilla/websocket"
)

// recordingRuns is the run feature as a chat socket sees it: the real hub
// streams the chat, and prompts, cancels, and answers are recorded.
type recordingRuns struct {
	hub        *runservice.Hub
	prompts    chan service.PromptInput
	responses  chan harnessservice.InteractionResponse
	mu         sync.Mutex
	startErr   error
	respondErr error
}

// socketClient is one browser connection to the chat socket.
type socketClient struct {
	t    *testing.T
	conn *websocket.Conn
}

// newRecordingRuns returns runs over the store's hub.
func newRecordingRuns(store service.Repository) *recordingRuns {
	return &recordingRuns{
		hub:       runservice.NewHub(store),
		prompts:   make(chan service.PromptInput, 4),
		responses: make(chan harnessservice.InteractionResponse, 4),
	}
}

// Follow subscribes to the chat's events after afterSeq.
func (r *recordingRuns) Follow(ctx context.Context, id chat.ID, afterSeq int64) (service.Feed, error) {
	subscription, err := r.hub.SubscribeAfter(ctx, id, afterSeq)
	if err != nil {
		return nil, err
	}
	return subscription, nil
}

// fail makes the following prompts fail with start and answers with
// respond.
func (r *recordingRuns) fail(start, respond error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.startErr, r.respondErr = start, respond
}

// Start records the prompt and fails with startErr.
func (r *recordingRuns) Start(input service.PromptInput, _ func(chat.Event)) error {
	r.prompts <- input
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.startErr
}

// CancelPrompt reports that nothing was running.
func (r *recordingRuns) CancelPrompt(context.Context, chat.ID) bool { return false }

// RespondInteraction records the answer and fails with respondErr.
func (r *recordingRuns) RespondInteraction(_ chat.ID, response harnessservice.InteractionResponse) error {
	r.responses <- response
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.respondErr
}

// newChatSocketServer serves the chat socket over runs, with the caller the
// auth middleware would record for the request's X-Test-Caller header.
func newChatSocketServer(t *testing.T, f *chatRoutesFixture, runs *recordingRuns, config transport.SocketConfig) *httptest.Server {
	t.Helper()
	chats := service.New(f.store, f.projects, nil)
	if config.RunContext == nil {
		config.RunContext = func(r *http.Request, _ string, _ bool) context.Context { return context.Background() }
	}
	socket := transport.NewSocket(chats, service.NewAccessService(chats, f.projects), service.NewLive(runs), config)
	mux := http.NewServeMux()
	socket.RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if email := r.Header.Get("X-Test-Caller"); email != "" {
			r = r.WithContext(callerContext(email))
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	return server
}

// dialChatSocket opens path on server as email.
func dialChatSocket(t *testing.T, server *httptest.Server, email, path string) *socketClient {
	t.Helper()
	header := http.Header{}
	if email != "" {
		header.Set("X-Test-Caller", email)
	}
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+path, header)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &socketClient{t: t, conn: conn}
}

// send writes raw as one message.
func (c *socketClient) send(raw string) {
	c.t.Helper()
	if err := c.conn.WriteMessage(websocket.TextMessage, []byte(raw)); err != nil {
		c.t.Fatal(err)
	}
}

// next reads the next event.
func (c *socketClient) next() chat.Event {
	c.t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var event chat.Event
	if err := c.conn.ReadJSON(&event); err != nil {
		c.t.Fatal(err)
	}
	return event
}

func TestPromptAckEventAccepted(t *testing.T) {
	ev := service.PromptAckEvent("q-1", true)
	if ev.Type != "system" || ev.Subtype != "prompt_accepted" {
		t.Fatalf("unexpected ack event: %#v", ev)
	}
	if ev.Seq != 0 {
		t.Fatalf("ack must be transient (no seq), got %d", ev.Seq)
	}
	var data struct {
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		t.Fatalf("ack data: %v", err)
	}
	if data.ClientID != "q-1" {
		t.Fatalf("ack clientId = %q, want %q", data.ClientID, "q-1")
	}
}

func TestPromptAckEventRejected(t *testing.T) {
	ev := service.PromptAckEvent("q-2", false)
	if ev.Type != "system" || ev.Subtype != "prompt_rejected" {
		t.Fatalf("unexpected ack event: %#v", ev)
	}
	var data struct {
		ClientID string `json:"clientId"`
	}
	if err := json.Unmarshal(ev.Data, &data); err != nil {
		t.Fatalf("ack data: %v", err)
	}
	if data.ClientID != "q-2" {
		t.Fatalf("ack clientId = %q, want %q", data.ClientID, "q-2")
	}
}

func TestChatPromptCannotSpoofItsRemoteAuthor(t *testing.T) {
	f := newChatRoutesFixture(t)
	meta, err := f.store.Create(context.Background(), chat.Meta{ID: "abcdef12", Title: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	runs := newRecordingRuns(f.store)
	server := newChatSocketServer(t, f, runs, transport.SocketConfig{})
	conn := dialChatSocket(t, server, "authenticated@example.com", "/ws/chat/"+string(meta.ID))
	if err := conn.conn.WriteJSON(map[string]any{"type": "prompt", "text": "hello", "browserDevice": "9f821c91-9bb0-4c6d-be77-c60e3f89591e", "userEmail": "spoofed@example.com", "actor": map[string]string{"email": "spoofed@example.com"}}); err != nil {
		t.Fatal(err)
	}
	select {
	case input := <-runs.prompts:
		if input.BrowserDevice != "9f821c91-9bb0-4c6d-be77-c60e3f89591e" {
			t.Fatalf("Browser device missing from prompt: %q", input.BrowserDevice)
		}
		if input.Email != "authenticated@example.com" {
			t.Fatalf("client-controlled author: %#v", input)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("prompt not received")
	}
}

// TestChatSocketChecksTheCallerAndProjectMembership pins the answers before
// the upgrade: a bad ID, a missing chat, no caller, and a project the caller
// is not a member of; members and the administrator get through.
func TestChatSocketChecksTheCallerAndProjectMembership(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), chat.Meta{ID: "c0ffee02", Title: "Members", ProjectID: chatRoutesProject}); err != nil {
		t.Fatal(err)
	}
	server := newChatSocketServer(t, f, newRecordingRuns(f.store), transport.SocketConfig{})
	for _, tc := range []struct {
		email, path string
		status      int
		body        string
	}{
		{chatRoutesMember, "/ws/chat/NOT-HEX", http.StatusBadRequest, "invalid chat id\n"},
		{chatRoutesMember, "/ws/chat/deadbeef", http.StatusNotFound, "chat not found\n"},
		{"", "/ws/chat/c0ffee02", http.StatusUnauthorized, "authentication required\n"},
		{chatRoutesOutsider, "/ws/chat/c0ffee02", http.StatusForbidden, "not a member of this project\n"},
		{chatRoutesMember, "/ws/chat/c0ffee02", http.StatusBadRequest, "Bad Request\n"},
		{chatRoutesAdmin, "/ws/chat/c0ffee02", http.StatusBadRequest, "Bad Request\n"},
	} {
		request, err := http.NewRequest(http.MethodGet, server.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tc.email != "" {
			request.Header.Set("X-Test-Caller", tc.email)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		// A plain GET that passes every check fails the upgrade with 400.
		if response.StatusCode != tc.status || string(body) != tc.body {
			t.Fatalf("GET %s as %q = %d %q, want %d %q", tc.path, tc.email, response.StatusCode, body, tc.status, tc.body)
		}
	}
}

// TestChatSocketStreamsTheChatAndAnswersItsMessages streams a chat after
// the since parameter and answers prompts, cancels, and the agent's
// questions, ignoring messages it cannot read.
func TestChatSocketStreamsTheChatAndAnswersItsMessages(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), chat.Meta{ID: "c0ffee01", Title: "Streamed"}); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"first", "second"} {
		if _, err := f.store.AppendEvent(context.Background(), "c0ffee01", chat.Event{T: 10, Type: "user", Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	runs := newRecordingRuns(f.store)
	type runCaller struct {
		email   string
		isAdmin bool
	}
	callers := make(chan runCaller, 1)
	server := newChatSocketServer(t, f, runs, transport.SocketConfig{
		AuthenticationDisabled: true,
		RunContext: func(_ *http.Request, email string, isAdmin bool) context.Context {
			callers <- runCaller{email, isAdmin}
			return context.Background()
		},
	})
	conn := dialChatSocket(t, server, "", "/ws/chat/c0ffee01?since=1")
	if event := conn.next(); event.Type != "user" || event.Text != "second" {
		t.Fatalf("replay after since = %+v", event)
	}
	if event := conn.next(); event.Type != "sync" {
		t.Fatalf("after the replay = %+v", event)
	}
	if caller := <-callers; caller.email != "" || !caller.isAdmin {
		t.Fatalf("run caller without authentication = %+v", caller)
	}

	conn.send(`not json`)
	conn.send(`{"type":"prompt","text":"hello","clientId":"q-1"}`)
	if input := <-runs.prompts; input.Prompt != "hello" || input.ChatID != "c0ffee01" || !input.IsAdmin || input.ParentContext == nil {
		t.Fatalf("prompt = %+v", input)
	}
	if event := conn.next(); event.Subtype != "prompt_accepted" {
		t.Fatalf("ack = %+v", event)
	}
	runs.fail(errors.New("chat is already running"), nil)
	conn.send(`{"type":"prompt","text":"again","clientId":"q-2"}`)
	<-runs.prompts
	if event := conn.next(); event.Subtype != "prompt_rejected" {
		t.Fatalf("rejection = %+v", event)
	}
	conn.send(`{"type":"prompt","text":"no ack"}`)
	<-runs.prompts
	conn.send(`{"type":"cancel"}`)
	if event := conn.next(); event.Type != "error" || event.Message != "no prompt is currently running" {
		t.Fatalf("cancel = %+v", event)
	}
	conn.send(`{"type":"interaction_response","interactionId":"ask-1","result":{"ok":true}}`)
	if response := <-runs.responses; response.ID != "ask-1" || string(response.Result) != `{"ok":true}` {
		t.Fatalf("answer = %+v", response)
	}
	runs.fail(nil, errors.New("no question is waiting"))
	conn.send(`{"type":"interaction_response","interactionId":"ask-2","error":{"message":"no"}}`)
	<-runs.responses
	if event := conn.next(); event.Type != "error" || event.Message != "no question is waiting" {
		t.Fatalf("failed answer = %+v", event)
	}
}

// TestChatSocketReplaysEverythingForAnInvalidSince treats a since that is
// not a sequence as zero.
func TestChatSocketReplaysEverythingForAnInvalidSince(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), chat.Meta{ID: "c0ffee01", Title: "Streamed"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.AppendEvent(context.Background(), "c0ffee01", chat.Event{T: 10, Type: "user", Text: "first"}); err != nil {
		t.Fatal(err)
	}
	server := newChatSocketServer(t, f, newRecordingRuns(f.store), transport.SocketConfig{AuthenticationDisabled: true})
	for _, since := range []string{"-3", "nope"} {
		conn := dialChatSocket(t, server, "", "/ws/chat/c0ffee01?since="+since)
		if event := conn.next(); event.Type != "user" || event.Text != "first" {
			t.Fatalf("since=%s replay = %+v", since, event)
		}
	}
}

// TestChatSocketAnswersLookupFailures pins the plain-text 500s: a chat that
// cannot be read, and a membership check that fails.
func TestChatSocketAnswersLookupFailures(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), chat.Meta{ID: "c0ffee02", Title: "Members", ProjectID: chatRoutesProject}); err != nil {
		t.Fatal(err)
	}
	chats := service.New(f.store, f.projects, nil)
	socket := transport.NewSocket(chats, service.NewAccessService(chats, brokenMembership{f.projects}), service.NewLive(newRecordingRuns(f.store)), transport.SocketConfig{
		RunContext: func(*http.Request, string, bool) context.Context { return context.Background() },
	})
	mux := http.NewServeMux()
	socket.RegisterRoutes(mux, websocket.Upgrader{})
	get := func() (int, string) {
		request := httptest.NewRequest(http.MethodGet, "/ws/chat/c0ffee02", nil).WithContext(callerContext(chatRoutesMember))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Code, response.Body.String()
	}
	if status, body := get(); status != http.StatusInternalServerError || body != "access check failed\n" {
		t.Fatalf("failed membership check = %d %q", status, body)
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	if status, _ := get(); status != http.StatusInternalServerError {
		t.Fatalf("unreadable chat = %d", status)
	}
}

// TestChatSocketClosesWhenTheStreamCannotOpen closes the connection after
// the upgrade when the chat's events cannot be followed.
func TestChatSocketClosesWhenTheStreamCannotOpen(t *testing.T) {
	f := newChatRoutesFixture(t)
	if _, err := f.store.Create(context.Background(), chat.Meta{ID: "c0ffee01", Title: "Streamed"}); err != nil {
		t.Fatal(err)
	}
	chats := service.New(f.store, f.projects, nil)
	socket := transport.NewSocket(chats, service.NewAccessService(chats, f.projects), service.NewLive(unfollowableRuns{newRecordingRuns(f.store)}), transport.SocketConfig{
		AuthenticationDisabled: true,
		RunContext:             func(*http.Request, string, bool) context.Context { return context.Background() },
	})
	mux := http.NewServeMux()
	socket.RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	conn := dialChatSocket(t, server, "", "/ws/chat/c0ffee01")
	_ = conn.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, _, err := conn.conn.ReadMessage()
	var timeout net.Error
	if err == nil || (errors.As(err, &timeout) && timeout.Timeout()) {
		t.Fatalf("socket stayed open without a stream: %v", err)
	}
}

// unfollowableRuns cannot follow any chat.
type unfollowableRuns struct{ *recordingRuns }

// Follow fails.
func (unfollowableRuns) Follow(context.Context, chat.ID, int64) (service.Feed, error) {
	return nil, errors.New("hub unavailable")
}
