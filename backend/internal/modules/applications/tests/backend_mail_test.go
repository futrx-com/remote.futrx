package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func mailApplication() service.Application {
	return service.Application{
		ID: "inbox", Name: "Inbox", Version: "1",
		Scopes:      []applications.Scope{applications.ScopeProject},
		Backend:     &service.ApplicationBackend{Mail: true},
		Permissions: permDeclared("project-use", "send", "organize"),
	}
}

func TestMailRequiresProjectOnlyManifest(t *testing.T) {
	if err := catalogValidate(t, mailApplication()); err != nil {
		t.Fatal(err)
	}
	for name, modify := range map[string]func(*service.Application){
		"global":         func(app *service.Application) { app.Scopes = append(app.Scopes, applications.ScopeGlobal) },
		"no project-use": func(app *service.Application) { app.Permissions = nil },
	} {
		t.Run(name, func(t *testing.T) {
			app := mailApplication()
			modify(&app)
			if err := catalogValidate(t, app); err == nil || !strings.Contains(err.Error(), "backend.mail") {
				t.Fatalf("validation = %v", err)
			}
		})
	}
}

type mailBroker struct {
	project string
	calls   []string
}

func (b *mailBroker) ApplicationMail(ctx context.Context, project, app string, in api.MailRequest) (api.MailResult, error) {
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || actor.Email != "member@example.test" || project != b.project || app != "inbox" {
		return api.MailResult{}, errors.New("wrong scope")
	}
	b.calls = append(b.calls, in.Action)
	return api.MailResult{}, nil
}

type mailHost struct {
	svcRecordingHost
	captured api.Mail
}

func (h *mailHost) Call(_ context.Context, _ api.Instance, r api.Request) (api.Response, error) {
	h.captured = r.Mail()
	if h.captured != nil {
		for _, action := range []string{"accounts", "list", "thread", "message", "send", "archive", "trash", "unknown"} {
			_, _ = h.captured.Do(context.Background(), api.MailRequest{Action: action})
		}
	}
	return api.Response{}, nil
}

func TestBackendMailRequiresCurrentRequestAndPermissions(t *testing.T) {
	const member = "member@example.test"
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p": {permInstance("installed", "inbox", "p")}}}
	for _, tc := range []struct {
		name, method, owner string
		optIn, use, send    bool
		want                string
		denied              bool
	}{
		{"send", "POST", member, true, true, true, "accounts list thread message send archive trash", false},
		{"read only", "POST", member, true, true, false, "accounts list thread message", false},
		{"safe method", "GET", member, true, true, true, "accounts list thread", false},
		{"no opt-in", "POST", member, false, true, true, "", false},
		{"no use", "POST", member, true, false, true, "", true},
		{"different actor", "POST", "other@example.test", true, true, true, "", true},
		{"no actor", "POST", "", true, true, true, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			broker, host := &mailBroker{project: "p"}, &mailHost{}
			app := mailApplication()
			app.Backend.Mail = tc.optIn
			auth := &permAuthorizer{allow: map[coreaccess.Check]bool{
				permCheck(app.ID, "project-use", "p"): tc.use,
				permCheck(app.ID, "organize", "p"):    tc.send,
				permCheck(app.ID, "send", "p"):        tc.send,
			}}
			s := permService(svcMapRegistry{app.ID: app}, store, host, auth, service.WithApplicationMail(broker))
			defer s.Close()
			r := api.Request{Method: tc.method, Caller: api.Caller{Email: "other@example.test", Permissions: []string{"send"}}}
			r = r.WithMail(api.MailFunc(func(context.Context, api.MailRequest) (api.MailResult, error) {
				t.Fatal("used a capability supplied in the request")
				return api.MailResult{}, nil
			}))
			_, err := s.CallBackend(permUser(tc.owner), "installed", r, svcCaller(member, false))
			if (err != nil) != tc.denied {
				t.Fatalf("denied = %v, got %v", tc.denied, err)
			}
			if host.captured != nil {
				_, err := host.captured.Do(context.Background(), api.MailRequest{Action: "accounts"})
				if !errors.Is(err, api.ErrMailUnavailable) {
					t.Errorf("expired capability returned %v", err)
				}
			}
			if got := strings.Join(broker.calls, " "); got != tc.want {
				t.Fatalf("vault calls = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestAgentMailAuthority verifies that even a backend trying every operation
// with all grants cannot submit or trash mail on a tool call.
func TestAgentMailAuthority(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	app := mailApplication()
	app.Backend.AgentTools = true
	if err := catalogValidate(t, app); err != nil {
		t.Fatal(err)
	}
	f.store.byProject["project"] = []applications.Instance{permInstance("installed", "inbox", "project")}
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{}}
	for _, action := range []string{"project-use", "send", "organize"} {
		auth.allow[permCheck(app.ID, action, "project")] = true
	}
	broker, host := &mailBroker{project: "project"}, &mailHost{}
	deps := f.dependencies()
	s := permService(svcMapRegistry{app.ID: app}, f.store, host, auth, service.WithApplicationMail(broker), service.WithAgentRuntime(t.Context(), deps), service.WithAgentToolURL("https://remote.test"))
	defer s.Close()
	access, err := s.IssueApplicationTools(t.Context(), runservice.ApplicationToolRequest{Actor: runservice.Actor{Email: "member@example.test"}, ChatID: "chat", ProjectID: "project"})
	if err != nil || access.Revoke == nil {
		t.Fatalf("grant: %v", err)
	}
	token := access.Env["REMOTE_APPLICATION_GRANT"]
	call := func() error {
		_, err := s.CallAgentApplication(t.Context(), token, app.ID, api.Request{Method: "POST", Path: "send"})
		return err
	}
	if err := call(); err != nil || strings.Join(broker.calls, " ") != "accounts list thread archive" {
		t.Fatalf("agent calls %v, %v", broker.calls, err)
	}
	broker.calls = nil
	delete(auth.allow, permCheck(app.ID, "organize", "project"))
	if err := call(); err != nil || strings.Join(broker.calls, " ") != "accounts list thread" {
		t.Fatalf("limited calls %v, %v", broker.calls, err)
	}
	access.Revoke()
	if !errors.Is(call(), applications.ErrInvalidAgentGrant) {
		t.Fatal("accepted revoked grant")
	}
}
