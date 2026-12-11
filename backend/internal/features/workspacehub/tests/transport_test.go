package tests

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/transport"
	"github.com/gorilla/websocket"
)

// serveSocket serves the workspace socket the way the server mounts it, with
// gorilla's default same-origin upgrader. caller is what the auth middleware
// recorded, or nil when the request is not signed in.
func serveSocket(t *testing.T, w *workspace, caller *coreaccess.Caller) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	transport.New(w.service).RegisterRoutes(mux, websocket.Upgrader{})
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if caller != nil {
			r = r.WithContext(coretransport.WithCaller(r.Context(), *caller))
		}
		mux.ServeHTTP(rw, r)
	}))
	t.Cleanup(server.Close)
	return server
}

// socketURL is the workspace socket's ws:// URL on server.
func socketURL(server *httptest.Server) string {
	return "ws" + strings.TrimPrefix(server.URL, "http") + workspacehub.Route
}

// dial connects to the workspace socket and closes it when the test ends.
func dial(t *testing.T, server *httptest.Server) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(socketURL(server), nil)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// readMessage returns the next message on conn exactly as sent.
func readMessage(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	kind, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if kind != websocket.TextMessage {
		t.Fatalf("message type = %d, want text", kind)
	}
	return string(payload)
}

// assertSocketClosed fails the test unless the server has closed conn.
func assertSocketClosed(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, payload, err := conn.ReadMessage()
	if err == nil {
		t.Fatalf("read %q, want the socket closed", payload)
	}
	var netErr interface{ Timeout() bool }
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatal("socket still open after 2s")
	}
}

// wire is how the socket writes value: one JSON document and a newline.
func wire(t *testing.T, value any) string {
	return mustJSON(t, value) + "\n"
}

func snapshotWire(t *testing.T, chats []chatservice.Meta, projects []projectservice.Meta) string {
	return wire(t, service.Snapshot{Type: workspacehub.MessageSnapshot, Chats: chats, Projects: projects})
}

func TestSocketRefusesCallerWhoIsNotSignedIn(t *testing.T) {
	w := memberWorkspace()
	server := serveSocket(t, w, nil)

	conn, response, err := websocket.DefaultDialer.Dial(socketURL(server), nil)
	if err == nil {
		_ = conn.Close()
		t.Fatal("the socket opened without a signed-in caller")
	}
	if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("handshake response = %v, want 401", response)
	}
	body, _ := io.ReadAll(response.Body)
	if string(body) != `{"error":"authentication required"}`+"\n" {
		t.Fatalf("body = %q", body)
	}
	if w.chats.listed() != 0 || w.projects.listed() != 0 {
		t.Fatal("the workspace was read for a caller who is not signed in")
	}
}

func TestSocketRefusesAnotherOrigin(t *testing.T) {
	w := memberWorkspace()
	server := serveSocket(t, w, &admin)

	header := http.Header{"Origin": {"https://sibling-app.example.com"}}
	conn, response, err := websocket.DefaultDialer.Dial(socketURL(server), header)
	if err == nil {
		_ = conn.Close()
		t.Fatal("the socket opened for another origin")
	}
	if response == nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("handshake response = %v, want 403", response)
	}
	if w.chats.listed() != 0 {
		t.Fatal("the workspace was read for a refused handshake")
	}
}

func TestSocketSendsSnapshotThenLiveEvents(t *testing.T) {
	w := memberWorkspace()
	conn := dial(t, serveSocket(t, w, &admin))

	if got, want := readMessage(t, conn), snapshotWire(t, w.chats.chats, w.projects.projects); got != want {
		t.Fatalf("snapshot = %s, want %s", got, want)
	}

	w.hub.PublishChatUpsert(chat("chat_secret", "proj_secret"))
	w.hub.PublishChatDelete("chat1")
	w.hub.PublishProjectUpsert(project("proj_new"))
	w.hub.PublishProjectDelete("proj_secret")
	for _, want := range []string{
		`{"type":"chat.upsert","chat":` + mustJSON(t, chat("chat_secret", "proj_secret")) + "}\n",
		`{"type":"chat.delete","id":"chat1"}` + "\n",
		`{"type":"project.upsert","project":` + mustJSON(t, project("proj_new")) + "}\n",
		`{"type":"project.delete","id":"proj_secret"}` + "\n",
	} {
		if got := readMessage(t, conn); got != want {
			t.Fatalf("event = %s, want %s", got, want)
		}
	}
}

func TestSocketShowsMemberOnlyWhatTheyMayReach(t *testing.T) {
	w := memberWorkspace()
	conn := dial(t, serveSocket(t, w, &member))

	want := snapshotWire(t,
		[]chatservice.Meta{chat("chat1", "proj1"), chat("loose_chat", "")},
		[]projectservice.Meta{project("proj1")},
	)
	if got := readMessage(t, conn); got != want {
		t.Fatalf("snapshot = %s, want %s", got, want)
	}

	w.hub.PublishProjectUpsert(project("proj_secret"))
	w.hub.PublishChatUpsert(chat("chat_secret", "proj_secret"))
	w.hub.PublishChatUpsert(chat("chat1", "proj1"))
	w.projects.revoke("proj1", member.Email)
	w.hub.PublishProjectUpsert(project("proj1"))
	w.hub.PublishChatDelete("marker")

	for _, want := range []string{
		`{"type":"chat.upsert","chat":` + mustJSON(t, chat("chat1", "proj1")) + "}\n",
		`{"type":"project.delete","id":"proj1"}` + "\n",
		`{"type":"chat.delete","id":"marker"}` + "\n",
	} {
		if got := readMessage(t, conn); got != want {
			t.Fatalf("event = %s, want %s", got, want)
		}
	}
}

func TestSocketReportsASnapshotFailureAndCloses(t *testing.T) {
	for name, breakIt := range map[string]func(*workspace){
		"chats":    func(w *workspace) { w.chats.err = errListFailed },
		"projects": func(w *workspace) { w.projects.listErr = errListFailed },
	} {
		t.Run(name, func(t *testing.T) {
			w := memberWorkspace()
			breakIt(w)
			conn := dial(t, serveSocket(t, w, &admin))

			if got := readMessage(t, conn); got != `{"message":"disk unavailable","type":"error"}`+"\n" {
				t.Fatalf("message = %s", got)
			}
			assertSocketClosed(t, conn)
		})
	}
}

func TestSocketClosesWhenTheBrowserFallsTooFarBehind(t *testing.T) {
	w := newWorkspace(nil)
	conn := dial(t, serveSocket(t, w, &member))
	readMessage(t, conn)

	// Stall the socket's writer inside a membership check, then publish more
	// than its buffer holds.
	entered, release := w.projects.holdChecks()
	defer release()
	w.hub.PublishProjectUpsert(project("proj1"))
	<-entered
	for i := 0; i <= workspacehub.SubscriptionBuffer; i++ {
		w.hub.PublishChatDelete("c")
	}
	release()

	// The writer sends what was buffered, then closes the socket so the
	// browser reconnects to a fresh snapshot.
	for i := 0; i < workspacehub.SubscriptionBuffer; i++ {
		if got := readMessage(t, conn); got != `{"type":"chat.delete","id":"c"}`+"\n" {
			t.Fatalf("buffered event %d = %s", i, got)
		}
	}
	assertSocketClosed(t, conn)
}

func TestSocketClosesOnAnOversizedMessage(t *testing.T) {
	w := newWorkspace(nil)
	conn := dial(t, serveSocket(t, w, &admin))
	readMessage(t, conn)

	if err := conn.WriteMessage(websocket.TextMessage, make([]byte, workspacehub.MaxMessageBytes+1)); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _, err := conn.ReadMessage()
	if !websocket.IsCloseError(err, websocket.CloseMessageTooBig) {
		t.Fatalf("read after an oversized message = %v, want close 1009", err)
	}
}

func TestSocketIgnoresWhatTheBrowserSends(t *testing.T) {
	w := newWorkspace(nil)
	conn := dial(t, serveSocket(t, w, &admin))
	readMessage(t, conn)

	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"hello"}`)); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	w.hub.PublishChatDelete("c1")
	if got := readMessage(t, conn); got != `{"type":"chat.delete","id":"c1"}`+"\n" {
		t.Fatalf("event = %s", got)
	}
}

func TestSocketPingsAnIdleBrowser(t *testing.T) {
	if testing.Short() {
		t.Skipf("waits %s for the first ping", workspacehub.PingInterval)
	}
	t.Parallel()
	w := newWorkspace(nil)
	conn := dial(t, serveSocket(t, w, &admin))
	readMessage(t, conn)

	_ = conn.SetReadDeadline(time.Time{})
	pinged := make(chan string, 1)
	conn.SetPingHandler(func(payload string) error {
		select {
		case pinged <- payload:
		default:
		}
		return nil
	})
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	select {
	case payload := <-pinged:
		if payload != workspacehub.PingPayload {
			t.Fatalf("ping payload = %q, want %q", payload, workspacehub.PingPayload)
		}
	case <-time.After(workspacehub.PingInterval + 5*time.Second):
		t.Fatalf("no ping within %s", workspacehub.PingInterval+5*time.Second)
	}
}
