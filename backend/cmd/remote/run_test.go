package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// TestDelegatedCLI exercises the real admission and event path with fake CLIs.
func TestDelegatedCLI(t *testing.T) {
	f := newChatRouteFixture(t)
	f.services.Auth = f.auth
	runservice.WithCLICatalog(cliChoices{}, cliChoices{})(f.services.Prompt)
	restart := func() http.Handler {
		s := newCLISessions(f.services)
		mux := http.NewServeMux()
		s.cli.RegisterRoutes(mux)
		return coremiddleware.NewAuth(s).Wrap(mux)
	}
	h := restart()
	member := f.session(t, "member@example.com")
	const grant = "/api/cli/access"
	const complete = "/api/cli/complete"
	const grantBody = `{"chatId":"c0ffee02"}`
	const prompt = `{"prompt":"ping"}`
	send := func(method, path, cookie, token, body string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: cookie})
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
		}
		if (want == 201 || path == "/api/cli/catalog" && want == 200) && !strings.Contains(w.Body.String(), "personal subscription") {
			t.Fatal("missing provider terms notice")
		}
		if path == "/api/cli/catalog" && want == 200 {
			if !strings.Contains(w.Body.String(), `"reasoningEfforts":["high"]`) || !strings.Contains(w.Body.String(), `"id":"work"`) || strings.Contains(w.Body.String(), "private") {
				t.Fatal(w.Body.String())
			}
			return ""
		}
		var result struct{ EnvironmentKey, Token, TurnID, Output string }
		if want == 201 || want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if want == 201 {
				if result.Token != "" || result.EnvironmentKey == "" {
					t.Fatal("expected environment key without credential")
				}
				secrets, err := f.projects.ListSecrets(coreaccess.ContextWithSystemActor(t.Context()), project.ID(f.alpha))
				if err != nil {
					t.Fatal(err)
				}
				for _, secret := range secrets {
					if secret.Key == result.EnvironmentKey && secret.Value != "" {
						return secret.Value
					}
				}
				t.Fatal("missing provisioned credential")
			}
			if want == 200 && (result.TurnID == "" || result.Output != "pong") {
				t.Fatal("missing turn output")
			}
		}
		return result.Token
	}
	send("POST", grant, "", "", grantBody, 401)
	send("POST", grant, member, "", `{"chatId":"c0ffee01"}`, 403)
	send("POST", grant, member, "", `{"chatId":"c0ffee03"}`, 403)
	old := send("POST", grant, member, "", grantBody, 201)
	token := send("POST", grant, member, "", grantBody, 201)
	h = restart()
	send("POST", complete, "", old, prompt, 401)
	send("POST", grant, "", token, grantBody, 401)
	send("POST", "/api/chats", "", token, grantBody, 401)
	send("POST", complete, member, "", prompt, 401)
	send("POST", complete, "", token, `{"prompt":" "}`, 400)
	send("POST", complete, "", token, `{"prompt":"ping","chatId":"c0ffee03"}`, 400)
	send("POST", complete, "", token, prompt+prompt, 400)
	finish := f.startRun("c0ffee02")
	send("POST", complete, "", token, prompt, 409)
	finish()
	send("POST", complete, "", token, prompt, 200)
	callers, _ := f.agent.recorded()
	if len(callers) != 1 || callers[0].Actor.Email != "member@example.com" || callers[0].Actor.IsAdmin {
		t.Fatalf("wrong caller: %+v", callers)
	}
	send("GET", "/api/cli/catalog", "", "", "", 401)
	send("GET", "/api/cli/catalog", "", token, "", 200)
	for _, bad := range []string{`"harness":"unknown"`, `"harness":"claude","model":"private"`, `"harness":"claude","model":"test","reasoningEffort":"invalid"`, `"harness":"claude","accountId":"other"`} {
		send("POST", complete, "", token, `{"prompt":"ping",`+bad+"}", 400)
	}
	send("POST", complete, "", token, `{"prompt":"ping","harness":"claude","model":"test","accountId":"work","reasoningEffort":"high"}`, 200)
	req := f.agent.last
	if req.Provider != "claude" || req.Model != "test" || req.AccountID != "work" || req.Preferences.ReasoningEffort != "high" {
		t.Fatal("selection did not reach provider")
	}
	send("POST", complete, "", token, prompt, 200)
	if f.agent.last.Provider != "codex" || f.agent.last.AccountID == "work" || f.agent.last.Model == "test" {
		t.Fatal("selection persisted")
	}
	f.createChat("c0ffee04", "CLI", "claude", f.alpha, chatSeedT)
	second := send("POST", grant, member, "", `{"chatId":"c0ffee04"}`, 201)
	send("POST", complete, "", second, prompt, 200)
	model := "changed-model"
	if _, err := f.services.Chats.Update(t.Context(), "c0ffee04", chatservice.UpdateInput{Model: &model}); err != nil {
		t.Fatal(err)
	}
	send("POST", complete, "", second, prompt, 200)
	if f.agent.last.Model != model {
		t.Fatal("updated chat defaults ignored")
	}
	_, err := f.projects.SetSecret(coreaccess.ContextWithSystemActor(t.Context()), project.ID(f.alpha), "REMOTE_CLI_TOKEN_c0ffee04", second)
	if err != nil {
		t.Fatal(err)
	}
	send("POST", complete, "", second, prompt, 401)
	send("DELETE", grant, member, "", grantBody, 204)
	send("POST", complete, "", token, prompt, 401)
}

type cliChoices struct{}

func (cliChoices) Usable(context.Context, harnessservice.ProviderID) map[string]string {
	return map[string]string{"default": "Default", "work": "Work"}
}
func (cliChoices) ListAuthorized(context.Context, string) ([]harnessservice.Capabilities, error) {
	return []harnessservice.Capabilities{{Provider: "claude", Models: []harnessservice.ModelCapability{{ID: "test", ReasoningEfforts: []harnessservice.CapabilityOption{{Value: "high"}}}, {ID: "private", Hidden: true}}}}, nil
}
