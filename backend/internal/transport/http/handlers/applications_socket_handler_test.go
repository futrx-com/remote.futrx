package httphandlers

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestIsSocketPath(t *testing.T) {
	for action, want := range map[string]struct {
		path string
		ok   bool
	}{
		"socket":      {"", true},
		"socket/ws":   {"ws", true},
		"socket/a/b":  {"a/b", true},
		"sockets":     {"", false},
		"backend/ws":  {"", false},
		"":            {"", false},
		"socketx/ws":  {"", false},
		"stop":        {"", false},
		"socket-more": {"", false},
	} {
		path, ok := isSocketPath(action)
		if path != want.path || ok != want.ok {
			t.Errorf("isSocketPath(%q) = %q, %v; want %q, %v", action, path, ok, want.path, want.ok)
		}
	}
}

func TestSocketRouteRequiresAWebSocketUpgrade(t *testing.T) {
	handler := &ApplicationsHandler{}
	for _, tc := range []struct {
		name    string
		method  string
		headers map[string]string
	}{
		{"plain GET", http.MethodGet, nil},
		{"upgrade header only", http.MethodGet, map[string]string{"Upgrade": "websocket"}},
		{"not a websocket", http.MethodGet, map[string]string{"Connection": "Upgrade", "Upgrade": "h2c"}},
		{"POST", http.MethodPost, map[string]string{"Connection": "Upgrade", "Upgrade": "websocket"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(tc.method, "/api/projects/p/applications/i/socket/ws", nil)
			for k, v := range tc.headers {
				request.Header.Set(k, v)
			}
			recorder := httptest.NewRecorder()
			handler.serveSocket(recorder, request, "i", "p", "ws")
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
		})
	}
}

// upstreamSocket accepts one upgrade, records what it was sent, answers 101 and
// then echoes whatever the client writes.
func upstreamSocket(t *testing.T) (*url.URL, <-chan *http.Request) {
	t.Helper()
	seen := make(chan *http.Request, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("upstream cannot hijack")
			return
		}
		conn, rw, err := hijacker.Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		_ = rw.Flush()
		buffer := make([]byte, 64)
		n, _ := rw.Read(buffer)
		_, _ = conn.Write(buffer[:n])
	}))
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	return target, seen
}

func TestSocketRelayForwardsTheUpgradeAndStreamsBothWays(t *testing.T) {
	upstream, seen := upstreamSocket(t)
	handler := &ApplicationsHandler{}
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.relaySocket(w, r, upstream, "ws")
	}))
	defer front.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	request := "GET /api/projects/p/applications/i/socket/ignored?ticket=abc.def HTTP/1.1\r\n" +
		"Host: remote.test\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
		"Cookie: remote_session=secret\r\nAuthorization: Bearer secret\r\n\r\n"
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(status, "101") {
		t.Fatalf("status line = %q, %v", status, err)
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if line == "\r\n" {
			break
		}
	}
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	echo := make([]byte, 4)
	if _, err := reader.Read(echo); err != nil || string(echo) != "ping" {
		t.Fatalf("echo = %q, %v", echo, err)
	}

	got := <-seen
	if got.URL.Path != "/ws" || got.URL.RawQuery != "ticket=abc.def" {
		t.Errorf("upstream saw %s?%s, want /ws?ticket=abc.def", got.URL.Path, got.URL.RawQuery)
	}
	if got.Header.Get("Cookie") != "" || got.Header.Get("Authorization") != "" {
		t.Errorf("credentials reached the service: cookie=%q authorization=%q", got.Header.Get("Cookie"), got.Header.Get("Authorization"))
	}
	if !isWebSocketUpgrade(got) {
		t.Errorf("the upgrade was not forwarded: %v", got.Header)
	}
}
