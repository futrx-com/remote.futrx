package tests

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type testVault struct{}

func (testVault) check(ctx context.Context, project, app string) bool {
	actor, ok := coreaccess.ActorFromContext(ctx)
	return ctx.Err() == nil && ok && actor.Email == httpMember && project == "p" && app == "editor"
}
func (v testVault) ApplicationList(ctx context.Context, project, app string) ([]api.SecretInfo, error) {
	if !v.check(ctx, project, app) {
		return nil, api.ErrSecretUnavailable
	}
	return []api.SecretInfo{{Key: "SITE", Protocol: "http"}}, nil
}
func (v testVault) ApplicationMail(ctx context.Context, project, app string, in api.MailRequest) (api.MailResult, error) {
	if !v.check(ctx, project, app) || in.Action != "accounts" {
		return api.MailResult{}, api.ErrMailUnavailable
	}
	return api.MailResult{Accounts: []api.MailAccount{{ID: "WORK"}}}, nil
}
func (v testVault) ApplicationHTTP(ctx context.Context, project, app string, in api.SecretHTTPRequest) (api.SecretHTTPResponse, error) {
	if !v.check(ctx, project, app) || in.Key != "SITE" || in.Method != "GET" {
		return api.SecretHTTPResponse{}, errors.New("private provider error")
	}
	return api.SecretHTTPResponse{Body: []byte("site"), Status: 200}, nil
}
func (v testVault) ApplicationDial(ctx context.Context, project, app, key string) (net.Conn, error) {
	if !v.check(ctx, project, app) || key != "DATA" {
		return nil, api.ErrSecretUnavailable
	}
	conn, peer := net.Pipe()
	go func() {
		defer peer.Close()
		peer.SetDeadline(time.Now().Add(5 * time.Second))
		msg := make([]byte, 4)
		if _, err := io.ReadFull(peer, msg); err == nil && string(msg) == "ping" {
			io.WriteString(peer, "pong")
		}
	}()
	return conn, nil
}

func secretsGateway(t *testing.T, host service.BackendHost) (*transport.Handler, http.Handler, *permAuthorizer) {
	t.Helper()
	setup := webNewSetup(t, nil)
	setup.svc.Close()
	setup.registry.update("editor", func(app *service.Application) {
		app.Web = nil
		app.Name = "Editor"
		app.Version = "1"
		app.FutrxApp = &service.ApplicationFutrxApp{Build: "one"}
		app.Backend = &service.ApplicationBackend{Secrets: true, TimeoutMS: 30000}
		app.Permissions = permDeclared("project-use")
	})
	instance, _ := setup.store.instance("e1")
	instance.FutrxApp = &applications.FutrxAppInstance{Subdomain: "editor", Port: 8100, Build: "one"}
	if err := setup.store.Put(t.Context(), instance); err != nil {
		t.Fatal(err)
	}
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{permCheck("editor", "project-use", "p"): true}}
	svc := service.New(setup.registry, setup.store, nil, nil, nil,
		service.WithProjectVisibility(setup.accounts, setup.projects),
		service.WithBackendHost(host), service.WithAuthorizer(auth), service.WithApplicationSecrets(testVault{}))
	t.Cleanup(svc.Close)
	handler := transport.New(svc).WithWeb(setup.config)
	return handler, coremiddleware.NewBrowserProtection(setup.config.BaseURL).Wrap(webGateway(handler)), auth
}

func secretsRequest(path, email string) *http.Request {
	r := httptest.NewRequest("POST", "https://"+webEditorHost+applications.AppBackendRoute+path, strings.NewReader("{}"))
	if email != "" {
		r.AddCookie(&http.Cookie{Name: webSessionCookie, Value: email})
	}
	r.Header.Set("X-Remote-Backend", "1")
	r.Header.Set("Origin", "https://"+webEditorHost)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Authorization", "Bearer private")
	return r
}

func TestProjectSecretsThroughBothInterfaces(t *testing.T) {
	host, _ := hostNewHost(t, hostCatalogOf(map[string]fs.FS{"editor": hostSourceFS(hostTestBackendSource)}), backendhost.Options{})
	handler, gateway, _ := secretsGateway(t, host)
	drawer := httpServeProject(handler, httpRequest("POST", "/api/projects/p/applications/e1/backend/secrets", "{}", httpMember))
	app := httpServe(gateway, secretsRequest("/secrets", httpMember))
	for name, res := range map[string]*httptest.ResponseRecorder{"drawer": drawer, "packaged": app} {
		if res.Code != 200 || res.Body.String() != "WORK/site/pong" {
			t.Errorf("%s returned %d %q", name, res.Code, res.Body.String())
		}
	}
}

func TestFutrxBackendScope(t *testing.T) {
	host := &httpBackendHost{response: api.Response{Status: 200, Headers: map[string][]string{"Set-Cookie": {"x=1"}, "Cache-Control": {"public"}, "Clear-Site-Data": {"*"}}}}
	_, gateway, auth := secretsGateway(t, host)
	send := func(r *http.Request, status int) *httptest.ResponseRecorder {
		t.Helper()
		w := httpServe(gateway, r)
		httpCheckStatus(t, "backend", w, status)
		return w
	}
	send(secretsRequest("/list", ""), 401)
	send(secretsRequest("/list", httpOther), 404)
	for _, header := range []string{"Origin", "X-Remote-Backend", "Sec-Fetch-Site", "Upgrade"} {
		req := secretsRequest("/list", httpMember)
		req.Header.Set(header, "other")
		send(req, 403)
	}
	send(secretsRequest("/../auth", httpMember), 400)
	large := secretsRequest("/list", httpMember)
	large.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", applications.MaxBackendRequestBytes+1)))
	send(large, 413)
	r := secretsRequest("/mail/list?projectId=foreign&instanceId=c1", httpMember)
	w := send(r, 200)
	_, calls, last := host.seen()
	if calls != 1 || last.Path != "mail/list" || last.Caller.Email != httpMember || last.Headers["Cookie"] != nil || last.Headers["Authorization"] != nil || last.Secrets() == nil {
		t.Fatal("identity, path, headers or capability")
	}
	if w.Header().Get("Set-Cookie") != "" || w.Header().Get("Clear-Site-Data") != "" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("unsafe response")
	}
	if _, err := last.Secrets().List(t.Context()); !errors.Is(err, api.ErrSecretUnavailable) {
		t.Fatal("retained SDK access")
	}
	delete(auth.allow, permCheck("editor", "project-use", "p"))
	send(secretsRequest("/mail/list", httpMember), 403)
	if _, called, _ := host.seen(); called != 1 {
		t.Fatal("permission removal was ignored")
	}
}

func TestProjectSecretManifestRequiresProjectUse(t *testing.T) {
	app := mailApplication()
	app.Backend = &service.ApplicationBackend{Secrets: true}
	if err := catalogValidate(t, app); err != nil {
		t.Fatal(err)
	}
	app.Permissions = nil
	if err := catalogValidate(t, app); err == nil {
		t.Fatal("missing project-use")
	}
	app.Permissions = permDeclared("project-use")
	app.Scopes = append(app.Scopes, applications.ScopeGlobal)
	if err := catalogValidate(t, app); err == nil {
		t.Fatal("global grants")
	}
}
