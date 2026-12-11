package transport

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	applicationsstorage "github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
	"github.com/gorilla/websocket"
)

// These tests run the applications feature's web routes the way
// NewHTTPHandler wires them: real sessions from the auth service, the auth
// middleware's Identify on the launch route and application origins, and the
// browser protection in front.

const webTestID = "abcdef123456"
const webTestHost = "editor--project.remote.test"

// webTestRegistry is a catalog of one application.
type webTestRegistry struct {
	application applicationsservice.Application
}

func (r *webTestRegistry) List() []applicationsservice.Application {
	return []applicationsservice.Application{r.application}
}
func (r *webTestRegistry) Get(id string) (applicationsservice.Application, bool) {
	return r.application, id == r.application.ID
}
func (*webTestRegistry) UIAsset(string, string) ([]byte, bool) { return nil, false }

// webTestUsers registers everyone but removed@, and admin@ as administrator.
type webTestUsers struct{}

func (webTestUsers) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.test", nil
}
func (webTestUsers) IsRegistered(_ context.Context, email string) (bool, error) {
	return email != "removed@example.test", nil
}
func (webTestUsers) AddBootstrapAdmin(context.Context, string) error { return nil }
func (webTestUsers) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return &authservice.UserDirectoryEntry{Email: "admin@example.test"}, nil
}

// webTestProjects shows its one project to members and administrators.
type webTestProjects struct{ project project.Meta }

func (p webTestProjects) ListVisible(_ context.Context, email string, isAdmin bool) ([]project.Meta, error) {
	if isAdmin || email == "member@example.test" {
		return []project.Meta{p.project}, nil
	}
	return nil, nil
}

// webFixture is a running editor installation in project "project" and the
// collaborators the wired handler is built from.
type webFixture struct {
	auth      *authservice.Service
	store     *applicationsstorage.Store
	registry  *webTestRegistry
	instance  applications.Instance
	projects  webTestProjects
	base      *url.URL
	transport http.RoundTripper
	options   []applicationsservice.Option
}

func newWebFixture(t *testing.T, baseURL string) *webFixture {
	t.Helper()
	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := authservice.New(context.Background(), authstorage.New(t.TempDir()), webTestUsers{},
		func(string, string, string) authservice.OAuthProvider { return callerOAuth{} },
		baseURL, []byte("web-fixture-signing-key"), twoFactor, sessions, authservice.Options{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 10,
			SessionHistoryLimit: 20, SetupTokenTTL: 30 * time.Minute,
		})
	if err != nil {
		t.Fatal(err)
	}
	store, err := applicationsstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry := &webTestRegistry{application: applicationsservice.Application{ID: "editor", Scopes: []applications.Scope{"project"}, Web: &applicationsservice.ApplicationWeb{Port: 8400, Subdomain: "editor"}}}
	instance := applications.Instance{ID: webTestID, ApplicationID: "editor", Scope: "project", ProjectID: "aaaa1111", Status: "running"}
	if err := store.Put(context.Background(), instance); err != nil {
		t.Fatal(err)
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	return &webFixture{auth: auth, store: store, registry: registry, instance: instance,
		projects: webTestProjects{project: project.Meta{ID: "aaaa1111", Slug: "project"}}, base: base}
}

// service builds the applications service the way services.go does for the
// web routes: with the account and project directories.
func (f *webFixture) service() *applicationsservice.Service {
	options := append([]applicationsservice.Option{applicationsservice.WithProjectVisibility(f.auth, f.projects)}, f.options...)
	return applicationsservice.New(f.registry, f.store, nil, nil, nil, options...)
}

// apps builds the applications handler the way NewHTTPHandler does.
func (f *webFixture) apps() *applicationstransport.Handler {
	return applicationstransport.New(f.service()).WithWeb(applicationstransport.WebConfig{
		PublicHost: f.base.Host,
		BaseURL:    f.auth.BaseURL(),
		Identify:   httpmiddleware.NewAuth(f.auth).Identify,
		Transport:  f.transport,
	})
}

func (f *webFixture) cookie(t *testing.T, email string) *http.Cookie {
	t.Helper()
	value, err := f.auth.IssueSession(context.Background(), authservice.User{Email: email, Sub: email}, authfeature.SignInMethodGoogle, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: authfeature.SessionCookieName, Value: value}
}

func (f *webFixture) handler() http.Handler {
	apps := f.apps()
	platform := http.NewServeMux()
	apps.RegisterRoutes(platform)
	platform.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "PLATFORM") })
	return httpmiddleware.NewBrowserProtection(f.auth.BaseURL()).Wrap(apps.WebHandler(platform))
}

// newTLSAskProjectHandler is a project handler with one project, answering
// certificate requests for the applications of service.
func newTLSAskProjectHandler(t *testing.T, publicHostname string, service *applicationsservice.Service) (*projecttransport.Handler, project.Meta) {
	t.Helper()
	repo, err := projectstorage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{}, nil, nil)
	project, err := projects.Create(
		rbac.ContextWithSystemActor(context.Background()),
		projectservice.CreateInput{Name: "TLS Ask Project"},
		"user@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	config := projecttransport.Config{PublicHostname: publicHostname, AuthenticationDisabled: true}
	if service != nil {
		config.ApplicationSubdomain = func(ctx context.Context, id, label string) (string, bool, error) {
			target, available, err := service.ProjectWebTargetBySubdomain(ctx, id, label)
			return target.Subdomain, available, err
		}
	}
	return projecttransport.New(projects, config), project
}

func TestApplicationWebAuthorizationAndLaunch(t *testing.T) {
	f := newWebFixture(t, "https://remote.test")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials reached application")
		}
		if r.Host != webTestHost || r.Header.Get("X-Forwarded-Proto") != "https" {
			t.Error("public origin lost")
		}
		fmt.Fprint(w, "APPLICATION "+r.URL.RequestURI())
	}))
	defer upstream.Close()
	f.transport = &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "project.lxd:8400" {
			t.Errorf("unexpected target %q", addr)
		}
		return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
	}}
	member := f.cookie(t, "member@example.test")
	for _, tc := range []struct {
		name, method, target string
		cookie               *http.Cookie
		status               int
		location, body       string
	}{
		{"launch", "GET", "https://remote.test/apps/project/editor/src/a%2Fb?line=7", member, 302, "https://" + webTestHost + "/src/a%2Fb?line=7", ""},
		{"bare launch", "GET", "https://remote.test/apps/project/editor", member, 302, "https://" + webTestHost + "/", ""},
		{"launch is read only", "POST", "https://remote.test/apps/project/editor/", member, 405, "", ""},
		{"app asset", "GET", "https://" + webTestHost + "/src/a%2Fb?line=7", member, 200, "", "APPLICATION /src/a%2Fb?line=7"},
		{"no platform API on app host", "GET", "https://" + webTestHost + "/api/projects", member, 200, "", "APPLICATION /api/projects"},
		{"no platform auth on app host", "GET", "https://" + webTestHost + "/auth/me", member, 200, "", "APPLICATION /auth/me"},
		{"no platform internal route", "GET", "https://" + webTestHost + "/internal/tls-ask", member, 200, "", "APPLICATION /internal/tls-ask"},
		{"removed installation origin", "GET", "https://" + webTestID + ".apps.remote.test/", member, 404, "", ""},
		{"malformed app host", "GET", "https://bad.remote.test/", member, 404, "", ""},
		{"unknown install", "GET", "https://unknown--project.remote.test/", member, 404, "", ""},
		{"nonmember", "GET", "https://" + webTestHost + "/", f.cookie(t, "other@example.test"), 404, "", ""},
		{"removed user", "GET", "https://" + webTestHost + "/", f.cookie(t, "removed@example.test"), 403, "", ""},
		{"admin", "GET", "https://" + webTestHost + "/", f.cookie(t, "admin@example.test"), 200, "", "APPLICATION /"},
		{"anonymous navigation", "GET", "https://" + webTestHost + "/", nil, 302, "https://remote.test/?return_to=" + url.QueryEscape("https://"+webTestHost+"/"), ""},
		{"anonymous write", "POST", "https://" + webTestHost + "/", nil, 401, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.target, nil)
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			req.Header.Set("Authorization", "Bearer should-not-leak")
			req.Header.Set("X-Forwarded-Host", "attacker.invalid")
			rec := httptest.NewRecorder()
			f.handler().ServeHTTP(rec, req)
			if rec.Code != tc.status || rec.Header().Get("Location") != tc.location || (tc.body != "" && rec.Body.String() != tc.body) {
				t.Fatalf("status=%d location=%q body=%q", rec.Code, rec.Header().Get("Location"), rec.Body.String())
			}
		})
	}
	for _, state := range []applications.InstanceStatus{"stopped", "error"} {
		f.instance.Status = state
		if err := f.store.Put(context.Background(), f.instance); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("GET", "https://"+webTestHost+"/", nil)
		req.AddCookie(member)
		rec := httptest.NewRecorder()
		f.handler().ServeHTTP(rec, req)
		if rec.Code != 404 {
			t.Fatalf("%s install returned %d", state, rec.Code)
		}
	}
}

func TestApplicationWebSocketOriginAndProxy(t *testing.T) {
	f := newWebFixture(t, "https://remote.test")
	upgrader := httptransport.NewUpgrader()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("cookie reached socket server")
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		kind, data, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(kind, data)
		}
	}))
	defer upstream.Close()
	f.transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
	}}
	gateway := httptest.NewServer(f.handler())
	defer gateway.Close()
	dialer := websocket.Dialer{NetDial: func(network, _ string) (net.Conn, error) {
		return net.Dial(network, strings.TrimPrefix(gateway.URL, "http://"))
	}}
	for _, origin := range []string{"https://" + webTestHost, "https://other--project.remote.test"} {
		header := http.Header{"Origin": {origin}, "Cookie": {f.cookie(t, "member@example.test").String()}}
		conn, response, err := dialer.Dial("ws://"+webTestHost+"/socket?x=1", header)
		if origin != "https://"+webTestHost {
			if err == nil {
				conn.Close()
				t.Fatal("cross-application socket accepted")
			}
			if response == nil || response.StatusCode != 403 {
				t.Fatalf("cross-origin response=%v err=%v", response, err)
			}
			response.Body.Close()
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
			t.Fatal(err)
		}
		_, data, err := conn.ReadMessage()
		conn.Close()
		if err != nil || string(data) != "hello" {
			t.Fatalf("echo=%q err=%v", data, err)
		}
	}
}

func TestApplicationWebCertificatesRequireRunningProjectInstall(t *testing.T) {
	f := newWebFixture(t, "https://remote.test")
	handler, project := newTLSAskProjectHandler(t, "remote.test", f.service())
	if err := f.store.Delete(context.Background(), f.instance.ID); err != nil {
		t.Fatal(err)
	}
	f.instance.ProjectID = string(project.ID)
	webHost := "editor--" + project.Slug + ".remote.test"
	for _, tc := range []struct {
		name, host string
		state      applications.InstanceStatus
		scope      applications.Scope
		projectID  string
		web        bool
		want       int
	}{
		{"removed installation origin", webTestID + ".apps.remote.test", "running", "project", string(project.ID), true, 404},
		{"running", webHost, "running", "project", string(project.ID), true, 200},
		{"unknown", "unknown--project.remote.test", "running", "project", string(project.ID), true, 404},
		{"malformed", "bad.remote.test", "running", "project", string(project.ID), true, 404},
		{"foreign suffix", webTestHost + ".evil.test", "running", "project", string(project.ID), true, 404},
		{"stopped", webHost, "stopped", "project", string(project.ID), true, 404},
		{"global", webHost, "running", "global", "", true, 404},
		{"missing project", webHost, "running", "project", "bbbb2222", true, 404},
		{"no web declaration", webHost, "running", "project", string(project.ID), false, 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.store.Delete(context.Background(), f.instance.ID); err != nil {
				t.Fatal(err)
			}
			f.instance.Status, f.instance.Scope, f.instance.ProjectID = tc.state, tc.scope, tc.projectID
			f.registry.application.Web = nil
			if tc.web {
				f.registry.application.Web = &applicationsservice.ApplicationWeb{Port: 8400, Subdomain: "editor"}
			}
			if err := f.store.Put(context.Background(), f.instance); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			handler.HandleTLSAsk(rec, httptest.NewRequest("GET", "/internal/tls-ask?domain="+url.QueryEscape(tc.host), nil))
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d", rec.Code, tc.want)
			}
		})
	}
}

func TestNamedApplicationWebHostUsesWildcard(t *testing.T) {
	for _, label := range []string{"code", "editor-2"} {
		t.Run(label, func(t *testing.T) {
			f := newWebFixture(t, "https://remote.test")
			f.registry.application.Web.Subdomain = label
			canonical := label + "--project.remote.test"
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "APP") }))
			defer upstream.Close()
			f.transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
			}}
			for _, host := range []string{canonical, "wrong--project.remote.test", webTestHost, "extra." + canonical} {
				request := httptest.NewRequest("GET", "https://"+host+"/api/", nil)
				request.AddCookie(f.cookie(t, "member@example.test"))
				response := httptest.NewRecorder()
				f.handler().ServeHTTP(response, request)
				want := 404
				if host == canonical {
					want = 200
				}
				if response.Code != want {
					t.Fatalf("host %s: status %d, want %d", host, response.Code, want)
				}
			}
			// Project origins retain authorization and follow the current installation.
			for _, email := range []string{"other@example.test", "removed@example.test"} {
				req := httptest.NewRequest("GET", "https://"+canonical+"/", nil)
				req.AddCookie(f.cookie(t, email))
				rec := httptest.NewRecorder()
				f.handler().ServeHTTP(rec, req)
				if rec.Code == 200 {
					t.Fatalf("unauthorized access: %s", email)
				}
			}
			if err := f.store.Delete(context.Background(), f.instance.ID); err != nil {
				t.Fatal(err)
			}
			f.instance.ID = "123456abcdef"
			if err := f.store.Put(context.Background(), f.instance); err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("GET", "https://"+canonical+"/", nil)
			req.AddCookie(f.cookie(t, "member@example.test"))
			rec := httptest.NewRecorder()
			f.handler().ServeHTTP(rec, req)
			if rec.Code != 200 {
				t.Fatalf("reinstall changed address: %d", rec.Code)
			}

			request := httptest.NewRequest("GET", "https://remote.test/apps/project/editor/?folder=%2Fworkspace", nil)
			request.AddCookie(f.cookie(t, "member@example.test"))
			response := httptest.NewRecorder()
			f.handler().ServeHTTP(response, request)
			if response.Header().Get("Location") != "https://"+canonical+"/?folder=%2Fworkspace" {
				t.Fatal(response.Header())
			}
			handler, project := newTLSAskProjectHandler(t, "remote.test", f.service())
			f.instance.ProjectID = string(project.ID)
			if err := f.store.Put(context.Background(), f.instance); err != nil {
				t.Fatal(err)
			}
			canonical = label + "--" + project.Slug + ".remote.test"
			// Caddy asks before issuing per host: only the canonical host of the
			// running installation is admitted.
			for host, want := range map[string]int{
				canonical: http.StatusOK,
				"wrong--" + project.Slug + ".remote.test": http.StatusNotFound,
				label + "--missing.remote.test":           http.StatusNotFound,
				"extra." + canonical:                      http.StatusNotFound,
				webTestHost:                               http.StatusNotFound,
			} {
				response := httptest.NewRecorder()
				handler.HandleTLSAsk(response, httptest.NewRequest("GET", "/internal/tls-ask?domain="+host, nil))
				if response.Code != want {
					t.Fatalf("TLS %s: status %d, want %d", host, response.Code, want)
				}
			}
			f.instance.Status = "stopped"
			if err := f.store.Put(context.Background(), f.instance); err != nil {
				t.Fatal(err)
			}
			response = httptest.NewRecorder()
			handler.HandleTLSAsk(response, httptest.NewRequest("GET", "/internal/tls-ask?domain="+canonical, nil))
			if response.Code != http.StatusNotFound {
				t.Fatalf("TLS %s: stopped installation admitted, got %d", canonical, response.Code)
			}
		})
	}
}

type webCapabilityPolicy struct {
	mu     sync.Mutex
	denied bool
	checks []rbac.Check
}

func (p *webCapabilityPolicy) setDenied(denied bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.denied = denied
}
func (p *webCapabilityPolicy) Require(ctx context.Context, check rbac.Check) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	actor, ok := rbac.ActorFromContext(ctx)
	if !ok || actor.Email != "member@example.test" {
		return rbac.ErrDenied
	}
	p.checks = append(p.checks, check)
	if p.denied {
		return rbac.ErrDenied
	}
	return nil
}

func TestCurrentIDEAndTerminalAdmissionAndRevocation(t *testing.T) {
	for _, app := range []struct{ id, label, key string }{
		{"code-server", "code", "workspace.ide.open"}, {"terminal", "terminal", "workspace.terminal.use"},
	} {
		t.Run(app.id, func(t *testing.T) {
			f := newWebFixture(t, "https://remote.test")
			f.registry.application.ID, f.registry.application.Web.Subdomain = app.id, app.label
			f.instance.ApplicationID = app.id
			if err := f.store.Put(context.Background(), f.instance); err != nil {
				t.Fatal(err)
			}
			policy := &webCapabilityPolicy{}
			f.options = []applicationsservice.Option{applicationsservice.WithWorkspaceAccess(workspaceaccessservice.New(policy))}
			called := false
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(200) }))
			defer upstream.Close()
			f.transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
			}}
			host := app.label + "--project.remote.test"
			for _, denied := range []bool{false, true} {
				policy.setDenied(denied)
				for _, route := range []string{"https://" + host + "/", "https://remote.test/apps/project/" + app.id} {
					for _, socket := range []bool{false, true} {
						if socket && strings.Contains(route, "/apps/") {
							continue
						}
						called = false
						req := httptest.NewRequest("GET", route, nil)
						req.AddCookie(f.cookie(t, "member@example.test"))
						if socket {
							req.Header.Set("Upgrade", "websocket")
							req.Header.Set("Connection", "Upgrade")
							req.Header.Set("Origin", "https://"+host)
						}
						response := httptest.NewRecorder()
						f.handler().ServeHTTP(response, req)
						if denied && (response.Code != 403 || called) {
							t.Fatalf("denied %s socket=%v status=%d proxy=%v", route, socket, response.Code, called)
						}
						if !denied && response.Code != 200 && response.Code != 302 {
							t.Fatalf("allowed: %d %s", response.Code, response.Body)
						}
					}
				}
			}
			for _, check := range policy.checks {
				if check.Permission != rbac.Key(app.key) || check.Scope != rbac.ProjectScope("aaaa1111") {
					t.Fatal(check)
				}
			}
			policy.setDenied(false)
			if err := f.service().RequireWebAccess(context.Background(), f.instance.ID); !errors.Is(err, rbac.ErrDenied) {
				t.Fatalf("anonymous service access: %v", err)
			}
		})
	}
}

func TestTerminalWebSocketPermissionAndRevocation(t *testing.T) {
	f := newWebFixture(t, "https://remote.test")
	host := "terminal--project.remote.test"
	f.registry.application.ID = "terminal"
	f.registry.application.Web.Subdomain = "terminal"
	f.instance.ApplicationID = "terminal"
	if err := f.store.Put(context.Background(), f.instance); err != nil {
		t.Fatal(err)
	}
	policy := &webCapabilityPolicy{}
	f.options = []applicationsservice.Option{applicationsservice.WithWorkspaceAccess(workspaceaccessservice.New(policy))}
	upgrader := httptransport.NewUpgrader()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("cookie reached socket server")
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		kind, data, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(kind, data)
		}
	}))
	defer upstream.Close()
	f.transport = &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, strings.TrimPrefix(upstream.URL, "http://"))
	}}
	gateway := httptest.NewServer(f.handler())
	defer gateway.Close()
	dialer := websocket.Dialer{NetDial: func(network, _ string) (net.Conn, error) {
		return net.Dial(network, strings.TrimPrefix(gateway.URL, "http://"))
	}}
	for _, origin := range []string{"https://" + host, "https://other--project.remote.test"} {
		header := http.Header{"Origin": {origin}, "Cookie": {f.cookie(t, "member@example.test").String()}}
		conn, response, err := dialer.Dial("ws://"+host+"/socket?x=1", header)
		if origin != "https://"+host {
			if err == nil {
				conn.Close()
				t.Fatal("cross-application socket accepted")
			}
			if response == nil || response.StatusCode != 403 {
				t.Fatalf("cross-origin response=%v err=%v", response, err)
			}
			response.Body.Close()
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.WriteMessage(websocket.TextMessage, []byte("hello")); err != nil {
			t.Fatal(err)
		}
		_, data, err := conn.ReadMessage()
		conn.Close()
		if err != nil || string(data) != "hello" {
			t.Fatalf("echo=%q err=%v", data, err)
		}
	}

	policy.setDenied(true)
	header := http.Header{"Origin": {"https://" + host}, "Cookie": {f.cookie(t, "member@example.test").String()}}
	conn, response, err := dialer.Dial("ws://"+host+"/socket", header)
	if err == nil {
		conn.Close()
		t.Fatal("revoked terminal upgraded")
	}
	if response == nil || response.StatusCode != 403 {
		t.Fatalf("revocation: %v %v", response, err)
	}
	response.Body.Close()
}
