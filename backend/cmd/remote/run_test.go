package main

import (
	"context"
	"encoding/json"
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
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	runtransport "github.com/futrx-com/remote.futrx.com/internal/modules/run/transport"
)

// TestWorkspaceCLI exercises a real Unix listener with fake providers.
func TestWorkspaceCLI(t *testing.T) {
	f := newChatRouteFixture(t)
	runservice.WithCLICatalog(cliChoices{}, cliChoices{})(f.services.Prompt)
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
	const existing = `{"prompt":"ping","chatId":"c0ffee02"}`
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
	completions := runservice.NewCompletions(f.services.ChatAccess, f.services.Prompt, f.projects, f.auth)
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
	finish := f.startRun("c0ffee02")
	send(complete, existing, 409)
	finish()
	id := send(complete, prompt, 200)
	m, err := f.services.Chats.Get(t.Context(), chat.ID(id))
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
	send(complete, `{"chatId":"c0ffee02","prompt":"ping","harness":"claude","model":"test","accountId":"work","reasoningEffort":"high"}`, 200)
	req := f.agent.last
	if req.Provider != "claude" || req.Model != "test" || req.AccountID != "work" || req.Preferences.ReasoningEffort != "high" {
		t.Fatal("selection did not reach provider")
	}
	send(complete, existing, 200)
	if f.agent.last.Provider != "codex" || f.agent.last.AccountID == "work" || f.agent.last.Model == "test" {
		t.Fatal("overrides persisted")
	}
	selected := send(complete, `{"prompt":"ping","harness":"claude","model":"test","accountId":"work","reasoningEffort":"high"}`, 200)
	send(complete, `{"prompt":"again","chatId":"`+selected+`"}`, 200)
	if f.agent.last.Model != "test" || f.agent.last.AccountID != "work" || f.agent.last.Preferences.ReasoningEffort != "high" {
		t.Fatal("initial choices missing on continuation")
	}
	if err := f.projects.AddAccess(system, alpha.ID, "other@example.com"); err != nil {
		t.Fatal(err)
	}
	send(catalog, "", 403)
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
