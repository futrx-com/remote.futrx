package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	runtransport "github.com/futrx-com/remote.futrx.com/internal/modules/run/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// privateFixture uses the same durable conversation runtime as the server.
func privateFixture(t *testing.T, f *chatRouteFixture, db chatservice.Database) (*runservice.PrivateChats, *runservice.Service, *runservice.Hub) {
	t.Helper()
	hub := runservice.NewHub(db)
	registry := harnessservice.NewRegistry()
	if err := registry.Register(f.agent); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(chatRouteCodex{f.agent}); err != nil {
		t.Fatal(err)
	}
	engine := runservice.New(db, f.projects, hub, registry, runservice.WithSharedAdmissions(f.services.Prompt), runservice.WithCLICatalog(cliChoices{}, cliChoices{}))
	chats := chatservice.New(db, chatRouteProjects{projects: f.projects}, hub, chatservice.WithAuthorizer(f.policy), chatservice.WithProviderPolicy(chatRouteProviders{}))
	return runservice.NewPrivateChats(chats, engine), engine, hub
}

// TestWorkspaceCLI exercises a real Unix listener with fake providers.
func TestWorkspaceCLI(t *testing.T) {
	f := newChatRouteFixture(t)
	db, err := chatservice.OpenAppDatabases(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	private, _, hub := privateFixture(t, f, db.Futrx)
	system := coreaccess.ContextWithSystemActor(t.Context())
	alpha, err := f.projects.Get(system, project.ID(f.alpha))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(alpha.Cwd, 0700); err != nil {
		t.Fatal(err)
	}
	const complete = "/api/cli/complete"
	const catalog = "/api/cli/catalog"
	const prompt = `{"prompt":"ping"}`
	const human = `{"prompt":"ping","chatId":"c0ffee02"}`
	public := f.open(t)
	for _, path := range []string{catalog, complete, "/api/cli/access"} {
		method := "POST"
		if path == catalog {
			method = "GET"
		}
		w := httptest.NewRecorder()
		public.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(prompt)))
		if w.Code != 404 && w.Code != 405 {
			t.Fatalf("public %s: %d", path, w.Code)
		}
	}
	completions := runservice.NewCompletions(private, f.projects, f.auth)
	sockets := runtransport.NewSockets(completions, os.Geteuid())
	defer sockets.Close()
	f.projects.SetWorkspaceSockets(sockets)
	sockets.Ready(f.alpha, alpha.Cwd)
	path := filepath.Join(alpha.Cwd, run.CLISocketName)
	if info, err := os.Lstat(path); err != nil || info.Mode().Perm() != 0600 || info.Mode()&os.ModeSocket == 0 {
		t.Fatalf("socket mode: %v %v", info, err)
	}
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}}
	defer client.CloseIdleConnections()
	send := func(route, body string, want int) string {
		t.Helper()
		method := "POST"
		if route == catalog {
			method = "GET"
		}
		r, err := http.NewRequestWithContext(t.Context(), method, "http://localhost"+route, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Remote-Project", f.beta)
		r.Header.Set("X-Remote-User", "admin@example.com")
		res, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want {
			t.Fatalf("%s %s: got %d want %d %s %v", route, body, res.StatusCode, want, data, err)
		}
		if want != 200 {
			return ""
		}
		if route == catalog {
			if !strings.Contains(string(data), `"reasoningEfforts":["high"]`) || !strings.Contains(string(data), `"id":"work"`) || strings.Contains(string(data), "private") {
				t.Fatal(string(data))
			}
			return ""
		}
		var result runservice.Completion
		if err := json.Unmarshal(data, &result); err != nil || result.Output != "pong" || result.TurnID == "" || result.ChatID == "" {
			t.Fatalf("missing turn output %s: %v", data, err)
		}
		return string(result.ChatID)
	}
	send(catalog, "", 200)
	send("/api/cli/access", prompt, 404)
	send("/api/chats", prompt, 404)
	for _, body := range []string{`{"prompt":" "}`, prompt + prompt, `{"prompt":"ping","projectId":"another"}`, `{"prompt":"ping","email":"admin@example.com"}`} {
		send(complete, body, 400)
	}
	for _, bad := range []string{`"harness":"unknown"`, `"harness":"claude","model":"private"`, `"harness":"claude","model":"test","reasoningEffort":"invalid"`, `"harness":"claude","accountId":"other"`} {
		send(complete, `{"prompt":"ping",`+bad+"}", 400)
	}
	// Even membership in the other project cannot change this socket's scope.
	if err := f.projects.AddAccess(system, project.ID(f.beta), "member@example.com"); err != nil {
		t.Fatal(err)
	}
	send(complete, `{"prompt":"ping","chatId":"c0ffee01"}`, 403)
	send(complete, `{"prompt":"ping","chatId":"c0ffee03"}`, 403)
	send(complete, human, 403)
	id := send(complete, prompt, 200)
	if _, err := f.services.Chats.Get(t.Context(), chat.ID(id)); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("publicly available: %v", err)
	}
	if _, err := db.Installed.Get(t.Context(), chat.ID(id)); !errors.Is(err, chat.ErrNotFound) {
		t.Fatalf("cross-store access: %v", err)
	}
	existing := `{"chatId":"` + id + `","prompt":"ping"}`
	rid, ok := hub.StartRun(chat.ID(id), func() {})
	if !ok {
		t.Fatal("busy")
	}
	send(complete, existing, 409)
	hub.FinishRun(chat.ID(id), rid)
	m, err := private.Get(t.Context(), chat.ID(id))
	if err != nil || string(m.ProjectID) != f.alpha || m.Provider != "claude" {
		t.Fatalf("wrong chat: %v %v", m, err)
	}
	callers, _ := f.agent.recorded()
	if len(callers) != 1 || callers[0].Actor.Email != "member@example.com" || callers[0].Actor.IsAdmin {
		t.Fatalf("wrong caller: %+v", callers)
	}
	if got := send(complete, `{"prompt":"again","chatId":"`+id+`"}`, 200); got != id {
		t.Fatal("did not continue chat")
	}
	send(complete, `{"chatId":"`+id+`","prompt":"ping","harness":"claude","model":"test","accountId":"work","reasoningEffort":"high"}`, 200)
	req := f.agent.last
	if req.Provider != "claude" || req.Model != "test" || req.AccountID != "work" || req.Preferences.ReasoningEffort != "high" {
		t.Fatal("selection did not reach provider")
	}
	send(complete, existing, 200)
	if f.agent.last.Provider != "claude" || f.agent.last.AccountID == "work" || f.agent.last.Model == "test" {
		t.Fatal("overrides persisted")
	}
	selected := send(complete, `{"prompt":"ping","harness":"claude","model":"test","accountId":"work","reasoningEffort":"high"}`, 200)
	send(complete, `{"prompt":"again","chatId":"`+selected+`"}`, 200)
	if f.agent.last.Model != "test" || f.agent.last.AccountID != "work" || f.agent.last.Preferences.ReasoningEffort != "high" {
		t.Fatal("initial choices missing on continuation")
	}
	history := func(id string, want int) {
		t.Helper()
		resp, err := client.Get("http://localhost/api/cli/chats/" + id)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("history status %d, want %d", resp.StatusCode, want)
		}
		if want == 200 && (!strings.Contains(string(data), "pong") || strings.Contains(string(data), "userEmail")) {
			t.Fatalf("invalid history: %s", data)
		}
	}
	history(id, 200)
	history("c0ffee02", 403)
	if err := f.projects.AddAccess(system, alpha.ID, "other@example.com"); err != nil {
		t.Fatal(err)
	}
	send(catalog, "", 403)
	history(id, 403)
	send(complete, existing, 403)
	if err := f.projects.RemoveAccess(system, alpha.ID, "other@example.com"); err != nil {
		t.Fatal(err)
	}
	sockets.Stop(f.alpha)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket remained after stop: %v", err)
	}
	sockets.Ready(f.alpha, alpha.Cwd)
	send(catalog, "", 200)
	if err := f.projects.RemoveAccess(system, alpha.ID, "member@example.com"); err != nil {
		t.Fatal(err)
	}
	send(catalog, "", 403)
	if err := f.projects.Delete(system, alpha.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("socket remained after delete")
	}
}

// TestAppChatIsolation checks the private database boundary through the public
// UI routes, application continuation, host restart and uninstall.
func TestAppChatIsolation(t *testing.T) {
	f := newChatRouteFixture(t)
	ctx := t.Context()
	root := t.TempDir()
	db, err := chatservice.OpenAppDatabases(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	installed, engine, _ := privateFixture(t, f, db.Installed)
	futrx, _, _ := privateFixture(t, f, db.Futrx)
	actor := runservice.Actor{Email: "member@example.com"}
	source, err := f.services.Chats.Get(ctx, "c0ffee02")
	if err != nil {
		t.Fatal(err)
	}
	create := func(app string) chat.Meta {
		t.Helper()
		m, err := installed.Create(ctx, actor, app, source, api.AgentSelection{})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	m := create("first")
	other := create("second")
	if m.ID == source.ID || m.ID == other.ID || create("first").ID != m.ID || m.Provider != source.Provider {
		t.Fatal("wrong template mapping")
	}
	h, err := engine.Start(runservice.StartInput{ChatID: m.ID, Actor: actor, Prompt: "privateNeedle", ApplicationInstanceID: "first"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := <-h.Done; result.Err != nil || result.Output != "pong" {
		t.Fatalf("private turn: %v", result.Err)
	}
	if _, err := futrx.Get(ctx, m.ID); !errors.Is(err, chat.ErrNotFound) {
		t.Fatal("installed chat reached Futrx app store")
	}
	public := f.open(t)
	for _, path := range []string{"/api/chats", "/api/chats/search?q=privateNeedle", "/api/chats/search-metadata", "/api/chats/" + string(m.ID)} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		if path == "/api/chats/search-metadata" {
			req = httptest.NewRequest("POST", path, strings.NewReader(`{"query":"privateNeedle"}`))
		}
		public.ServeHTTP(w, req)
		if strings.Contains(w.Body.String(), string(m.ID)) || strings.Contains(w.Body.String(), "privateNeedle") {
			t.Fatalf("leak through %s", path)
		}
		if strings.HasSuffix(path, string(m.ID)) {
			if w.Code == 200 {
				t.Fatal("private deep link succeeded")
			}
		} else if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := chatservice.MigrateAppDatabases(ctx, root); err != nil {
		t.Fatal(err)
	}
	reopened, err := chatservice.OpenAppDatabases(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	installed, _, _ = privateFixture(t, f, reopened.Installed)
	if create("first").ID != m.ID {
		t.Fatal("lost template mapping")
	}
	page, err := installed.EventPage(ctx, m.ID, chat.EventPageQuery{})
	if err != nil || len(page.Events) == 0 || page.Events[0].Text != "privateNeedle" {
		t.Fatalf("lost private messages: %+v %v", page, err)
	}
	if err := installed.RemoveInstance(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := installed.Get(ctx, m.ID); !errors.Is(err, chat.ErrNotFound) {
		t.Fatal("orphan chat")
	}
	if _, err := installed.Get(ctx, other.ID); err != nil {
		t.Fatal("removed unrelated chat")
	}
}

// TestWorkspaceSocketPaths ensures an untrusted workspace cannot redirect host
// permission changes and shutdown only removes the endpoint it created.
func TestWorkspaceSocketPaths(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "workspace")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cwd, run.CLISocketName)
	sockets := runtransport.NewSockets(nil, os.Geteuid())
	defer sockets.Close()
	target := filepath.Join(cwd, "keep")
	if err := os.WriteFile(target, []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	sockets.Ready("alpha", cwd)
	if link, err := os.Readlink(path); err != nil || link != target {
		t.Fatal("socket replaced symlink")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	old, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	old.SetUnlinkOnClose(false)
	old.Close()
	sockets.Ready("alpha", cwd)
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	if err := os.Rename(target, path); err != nil {
		t.Fatal(err)
	}
	sockets.Close()
	if data, err := os.ReadFile(path); err != nil || string(data) != "keep" {
		t.Fatal("removed replacement")
	}
}

// cliChoices advertises one visible model and two accounts.
type cliChoices struct{}

func (cliChoices) Usable(context.Context, harnessservice.ProviderID) map[string]string {
	return map[string]string{"default": "Default", "work": "Work"}
}
func (cliChoices) ListAuthorized(context.Context, string) ([]harnessservice.Capabilities, error) {
	return []harnessservice.Capabilities{{Provider: "claude", Models: []harnessservice.ModelCapability{{ID: "test", ReasoningEfforts: []harnessservice.CapabilityOption{{Value: "high"}}}, {ID: "private", Hidden: true}}}}, nil
}
