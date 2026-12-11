package tests

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// webSocketSetup is project p (slug proj), visible to httpMember, holding
// i, a running "shell" whose service accepts relayed sockets on 7681; term,
// the terminal, which also does; and plain, whose application declares none.
type webSocketSetup struct {
	store    *httpStore
	projects *httpProjects
	policy   *httpPolicy
	svc      *service.Service
	handler  *transport.Handler
	dialed   chan string
}

func webNewSocketSetup(t *testing.T, upstream *httptest.Server, options ...service.Option) *webSocketSetup {
	t.Helper()
	scopes := []service.Scope{applications.ScopeProject}
	registry := httpNewRegistry(
		service.Application{ID: "shell", Scopes: scopes, Socket: &service.ApplicationSocket{Port: 7681}},
		service.Application{ID: "terminal", Scopes: scopes, Socket: &service.ApplicationSocket{Port: 7682}},
		service.Application{ID: "plain", Scopes: scopes},
	)
	store := httpNewStore(
		service.Instance{ID: "i", ApplicationID: "shell", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
		service.Instance{ID: "term", ApplicationID: "terminal", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
		service.Instance{ID: "plain", ApplicationID: "plain", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
	)
	projects := &httpProjects{projects: []projectservice.Meta{{ID: "p", Slug: "proj"}}, members: map[string]bool{httpMember: true}}
	policy := &httpPolicy{}
	options = append([]service.Option{
		service.WithProjectVisibility(&httpAccounts{}, projects),
		service.WithWorkspaceAccess(workspaceaccessservice.New(policy)),
	}, options...)
	svc := service.New(registry, store, nil, nil, nil, options...)
	setup := &webSocketSetup{store: store, projects: projects, policy: policy, svc: svc, dialed: make(chan string, 16)}
	config := transport.WebConfig{}
	if upstream != nil {
		config.Transport = webDialer(upstream, setup.dialed)
	}
	setup.handler = transport.New(svc).WithWeb(config)
	return setup
}

// webUpgrade asks to upgrade r to a WebSocket.
func webUpgrade(r *http.Request) *http.Request {
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	return r
}

// webRecordingUpstream answers every request 200 and reports the path it was
// asked for.
func webRecordingUpstream(t *testing.T) (*httptest.Server, <-chan string) {
	t.Helper()
	paths := make(chan string, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		_, _ = w.Write([]byte("UPSTREAM"))
	}))
	t.Cleanup(server.Close)
	return server, paths
}

func TestIsSocketPath(t *testing.T) {
	upstream, paths := webRecordingUpstream(t)
	setup := webNewSocketSetup(t, upstream)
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
		target := "/api/projects/p/applications/i"
		if action != "" {
			target += "/" + action
		}
		recorder := httpServeProject(setup.handler, webUpgrade(httpRequest(http.MethodGet, target, "", httpMember)))
		var path string
		relayed := false
		select {
		case seen := <-paths:
			relayed, path = true, strings.TrimPrefix(seen, "/")
		default:
		}
		if relayed != want.ok || path != want.path {
			t.Errorf("%q relayed = %v to %q (status %d); want %v to %q", action, relayed, path, recorder.Code, want.ok, want.path)
		}
	}
}

func TestSocketRouteRequiresAWebSocketUpgrade(t *testing.T) {
	setup := webNewSocketSetup(t, nil)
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
			request := httpRequest(tc.method, "/api/projects/p/applications/i/socket/ws", "", httpMember)
			for k, v := range tc.headers {
				request.Header.Set(k, v)
			}
			recorder := httpServeProject(setup.handler, request)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", recorder.Code)
			}
		})
	}
}

// webUpstreamSocket accepts one upgrade, records what it was sent, answers 101
// and then echoes whatever the client writes.
func webUpstreamSocket(t *testing.T) (*httptest.Server, <-chan *http.Request) {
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
	return server, seen
}

func TestSocketRelayForwardsTheUpgradeAndStreamsBothWays(t *testing.T) {
	upstream, seen := webUpstreamSocket(t)
	setup := webNewSocketSetup(t, upstream)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The project handler has authorized the member and hands the
		// request on.
		r = httpAs(r, httpMember, false)
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/projects/"), "/", 3)
		setup.handler.HandleProject(w, r, parts[0], parts)
	}))
	defer front.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(front.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	request := "GET /api/projects/p/applications/i/socket/ws?ticket=abc.def HTTP/1.1\r\n" +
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
	if !strings.Contains(strings.ToLower(got.Header.Get("Connection")), "upgrade") || !strings.EqualFold(got.Header.Get("Upgrade"), "websocket") {
		t.Errorf("the upgrade was not forwarded: %v", got.Header)
	}
	// The upstream is the project's own container on the declared port.
	if addr := <-setup.dialed; addr != "proj.lxd:7681" {
		t.Errorf("relay dialed %q, want proj.lxd:7681", addr)
	}
}

// Every refusal of the socket route, in the order it checks: the target, who
// is calling, which projects they see, and their workspace access.
func TestHTTPSocketRelayRefusals(t *testing.T) {
	upstream, paths := webRecordingUpstream(t)
	setup := webNewSocketSetup(t, upstream)
	serve := func(target, email string) *httptest.ResponseRecorder {
		return httpServeProject(setup.handler, webUpgrade(httpRequest(http.MethodGet, target, "", email)))
	}

	for _, tc := range []struct {
		name, target, email string
		want                int
	}{
		{"no socket declared", "/api/projects/p/applications/plain/socket", httpMember, http.StatusNotFound},
		{"anonymous", "/api/projects/p/applications/i/socket", "", http.StatusUnauthorized},
		{"project not visible", "/api/projects/p/applications/i/socket", httpOther, http.StatusNotFound},
		{"terminal admitted", "/api/projects/p/applications/term/socket", httpMember, http.StatusOK},
	} {
		httpCheckStatus(t, tc.name, serve(tc.target, tc.email), tc.want)
	}
	if path := <-paths; path != "/" {
		t.Errorf("terminal relayed to %q", path)
	}

	setup.policy.set(coreaccess.ErrDenied)
	httpCheckStatus(t, "terminal revoked", serve("/api/projects/p/applications/term/socket", httpMember), http.StatusForbidden)
	if len(paths) != 0 {
		t.Error("a revoked terminal reached its service")
	}
	setup.policy.set(nil)

	// The instance is read three times: by the ownership guard, the socket
	// lookup, and the workspace access check.
	setup.store.failGet(func(call int) bool { return call == 2 }, errors.New("store offline"))
	httpCheckStatus(t, "socket lookup failure", serve("/api/projects/p/applications/i/socket", httpMember), http.StatusInternalServerError)
	setup.store.failGet(func(call int) bool { return call == 3 }, errors.New("store offline"))
	recorder := serve("/api/projects/p/applications/i/socket", httpMember)
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "offline") {
		t.Errorf("access check failure = %d %s, want a 500 that keeps its details in the log", recorder.Code, recorder.Body)
	}
	setup.store.withoutHooks()

	setup.projects.err = errors.New("directory offline")
	httpCheckStatus(t, "project directory failure", serve("/api/projects/p/applications/i/socket", httpMember), http.StatusInternalServerError)

	hidden := webNewSocketSetup(t, upstream)
	hidden.handler = transport.New(service.New(httpNewRegistry(service.Application{ID: "shell", Scopes: []service.Scope{applications.ScopeProject},
		Socket: &service.ApplicationSocket{Port: 7681}}), hidden.store, nil, nil, nil))
	httpCheckStatus(t, "no project visibility", httpServeProject(hidden.handler,
		webUpgrade(httpRequest(http.MethodGet, "/api/projects/p/applications/i/socket", "", httpMember))), http.StatusServiceUnavailable)
}
