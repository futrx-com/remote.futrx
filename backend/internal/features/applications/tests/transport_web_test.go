package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

const (
	webSessionCookie = "test_session"
	webEditorHost    = "editor--project.remote.test"
	webCodeHost      = "code--project.remote.test"
)

// webIdentify stands in for the auth middleware's Identify: a request that
// carries the test session cookie gets that caller and actor, and every
// request passes through.
func webIdentify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cookie, err := r.Cookie(webSessionCookie); err == nil && cookie.Value != "" {
			r = httpAs(r, cookie.Value, cookie.Value == httpAdmin)
		}
		next.ServeHTTP(w, r)
	})
}

// webSetup is project p (slug "project"), visible to httpMember, with the
// running "editor" (editor--project, port 8400) and IDE (code--project,
// port 8080), served under remote.test.
type webSetup struct {
	registry *httpRegistry
	store    *httpStore
	accounts *httpAccounts
	projects *httpProjects
	policy   *httpPolicy
	svc      *service.Service
	config   transport.WebConfig
	dialed   chan string
}

func webNewSetup(t *testing.T, upstream *httptest.Server) *webSetup {
	t.Helper()
	scopes := []service.Scope{applications.ScopeProject}
	setup := &webSetup{
		registry: httpNewRegistry(
			service.Application{ID: "editor", Scopes: scopes, Web: &service.ApplicationWeb{Port: 8400, Subdomain: "editor"}},
			service.Application{ID: "code-server", Scopes: scopes, Web: &service.ApplicationWeb{Port: 8080, Subdomain: "code"}},
		),
		store: httpNewStore(
			service.Instance{ID: "e1", ApplicationID: "editor", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
			service.Instance{ID: "c1", ApplicationID: "code-server", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning},
		),
		accounts: &httpAccounts{},
		projects: &httpProjects{projects: []projectservice.Meta{{ID: "p", Slug: "project"}}, members: map[string]bool{httpMember: true}},
		policy:   &httpPolicy{},
		dialed:   make(chan string, 64),
		config:   transport.WebConfig{PublicHost: "remote.test", BaseURL: "https://remote.test", Identify: webIdentify},
	}
	if upstream != nil {
		setup.config.Transport = webDialer(upstream, setup.dialed)
	}
	setup.svc = service.New(setup.registry, setup.store, nil, nil, nil,
		service.WithProjectVisibility(setup.accounts, setup.projects),
		service.WithWorkspaceAccess(workspaceaccessservice.New(setup.policy)))
	return setup
}

// handler is the gateway in front of a platform that answers PLATFORM.
func (s *webSetup) handler() http.Handler {
	return webGateway(transport.New(s.svc).WithWeb(s.config))
}

// webGateway puts apps in front of a platform that answers PLATFORM.
func webGateway(apps *transport.Handler) http.Handler {
	platform := http.NewServeMux()
	apps.RegisterRoutes(platform)
	platform.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "PLATFORM") })
	return apps.WebHandler(platform)
}

// webSend sends method target through handler, signed in as email unless it
// is empty.
func webSend(handler http.Handler, method, target, email string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, nil)
	if email != "" {
		request.AddCookie(&http.Cookie{Name: webSessionCookie, Value: email})
	}
	return httpServe(handler, request)
}

// webEchoUpstream answers APPLICATION and the request URI.
func webEchoUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "APPLICATION "+r.URL.RequestURI())
	}))
	t.Cleanup(server.Close)
	return server
}

func TestApplicationWebProxyStripsPlatformCookiesAndKeepsRoute(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/src/file" || r.URL.RawQuery != "line=7" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("upstream request: path=%q query=%q cookie=%q", r.URL.Path, r.URL.RawQuery, r.Header.Get("Cookie"))
		}
		if r.Host != webEditorHost || r.Header.Get("X-Forwarded-Proto") != "https" {
			t.Errorf("public origin lost: host=%q proto=%q", r.Host, r.Header.Get("X-Forwarded-Proto"))
		}
		w.Header().Set("Set-Cookie", "remote_session=stolen")
		w.Header().Set("Clear-Site-Data", `"cookies"`)
		w.Header().Set("Location", "/signin")
		w.Header().Set("Service-Worker-Allowed", "/")
		w.WriteHeader(http.StatusFound)
	}))
	defer upstream.Close()
	setup := webNewSetup(t, upstream)
	req := httptest.NewRequest(http.MethodGet, "https://"+webEditorHost+"/src/file?line=7", nil)
	req.Header.Add("Cookie", webSessionCookie+"="+httpMember+"; remote_session=secret; remote_2fa_pending=pending; remote_oauth_state=state; return_to=target")
	req.Header.Add("Cookie", "remote_share=grant; application_cookie=value")
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	setup.handler().ServeHTTP(rec, req)
	response := rec.Result()
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusFound || response.Header.Get("Set-Cookie") != "" ||
		response.Header.Get("Location") != "/signin" || response.Header.Get("Clear-Site-Data") != "" ||
		response.Header.Get("Service-Worker-Allowed") != "/" {
		t.Fatalf("proxy response: status=%d cookie=%q location=%q workerScope=%q", response.StatusCode,
			response.Header.Get("Set-Cookie"), response.Header.Get("Location"),
			response.Header.Get("Service-Worker-Allowed"))
	}
	if response.Header.Get("Cache-Control") != "private, no-store" || response.Header.Get("Origin-Agent-Cluster") != "?1" {
		t.Errorf("proxy response headers: %v", response.Header)
	}
	if addr := <-setup.dialed; addr != "project.lxd:8400" {
		t.Errorf("proxy dialed %q, want project.lxd:8400", addr)
	}
}

func TestApplicationWebRouteRejectsMalformedNames(t *testing.T) {
	mux := httpMux(transport.New(nil))
	// The launch handler is asked directly, as a router that did not clean
	// the path would ask it.
	launch, pattern := mux.Handler(httptest.NewRequest(http.MethodGet, "/apps/project/editor/", nil))
	if pattern != applications.LaunchRoute {
		t.Fatalf("launch route pattern = %q", pattern)
	}
	for _, path := range []string{"/apps/../editor/", "/apps/project/../", "/apps/project/@editor/"} {
		rec := httpServe(launch, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", path, rec.Code)
		}
		// Through the router the names never reach an application origin either.
		routed := httpServe(mux, httptest.NewRequest(http.MethodGet, path, nil))
		if location := routed.Header().Get("Location"); routed.Code == http.StatusFound || strings.Contains(location, "--") {
			t.Errorf("%s routed: status %d location %q", path, routed.Code, location)
		}
	}
}

// The application origins: what reaches the application, and every answer
// short of it.
func TestWebApplicationHostAdmission(t *testing.T) {
	upstream := webEchoUpstream(t)
	setup := webNewSetup(t, upstream)
	handler := setup.handler()
	signIn := "https://remote.test/?return_to=" + url.QueryEscape("https://"+webEditorHost+"/a?b=1")
	for _, tc := range []struct {
		name, method, target, email string
		status                      int
		location, body              string
	}{
		{"platform", http.MethodGet, "https://remote.test/api/x", httpMember, 200, "", "PLATFORM"},
		{"application", http.MethodGet, "https://" + webEditorHost + "/a?b=1", httpMember, 200, "", "APPLICATION /a?b=1"},
		{"platform paths stay with the application", http.MethodGet, "https://" + webEditorHost + "/api/projects", httpMember, 200, "", "APPLICATION /api/projects"},
		{"administrator", http.MethodGet, "https://" + webEditorHost + "/", httpAdmin, 200, "", "APPLICATION /"},
		{"not a named host", http.MethodGet, "https://bad.remote.test/", httpMember, 404, "", ""},
		{"unknown application", http.MethodGet, "https://unknown--project.remote.test/", httpMember, 404, "", ""},
		{"unknown project", http.MethodGet, "https://editor--elsewhere.remote.test/", httpMember, 404, "", ""},
		{"not a member", http.MethodGet, "https://" + webEditorHost + "/", httpOther, 404, "", ""},
		{"not registered", http.MethodGet, "https://" + webEditorHost + "/", httpRemoved, 403, "", ""},
		{"anonymous navigation", http.MethodGet, "https://" + webEditorHost + "/a?b=1", "", 302, signIn, ""},
		{"anonymous write", http.MethodPost, "https://" + webEditorHost + "/", "", 401, "", ""},
	} {
		recorder := webSend(handler, tc.method, tc.target, tc.email)
		if recorder.Code != tc.status || recorder.Header().Get("Location") != tc.location || (tc.body != "" && recorder.Body.String() != tc.body) {
			t.Errorf("%s: status=%d location=%q body=%q", tc.name, recorder.Code, recorder.Header().Get("Location"), recorder.Body)
		}
	}

	// An anonymous socket is never sent to sign in.
	socket := httptest.NewRequest(http.MethodGet, "https://"+webEditorHost+"/socket", nil)
	socket.Header.Set("Upgrade", "websocket")
	httpCheckStatus(t, "anonymous socket", httpServe(handler, socket), http.StatusUnauthorized)

	// A stopped installation has no origin.
	stopped, _ := setup.store.instance("e1")
	stopped.Status = applications.StatusStopped
	_ = setup.store.Put(context.Background(), stopped)
	httpCheckStatus(t, "stopped", webSend(handler, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusNotFound)
	stopped.Status = applications.StatusRunning
	_ = setup.store.Put(context.Background(), stopped)

	setup.store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "installation lookup failure", webSend(handler, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusInternalServerError)
	setup.store.withoutHooks()

	setup.projects.err = errors.New("directory offline")
	httpCheckStatus(t, "project directory failure", webSend(handler, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusInternalServerError)
	setup.projects.err = nil

	setup.accounts.adminErr = errors.New("directory offline")
	httpCheckStatus(t, "account directory failure", webSend(handler, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusInternalServerError)
	setup.accounts.adminErr = nil
}

// An http deployment forwards http and cannot send an anonymous visitor
// through a sign-in on an insecure origin; without identification every
// request is anonymous, and a caller attached by the router still counts.
func TestWebApplicationHostConfiguration(t *testing.T) {
	protos := make(chan string, 8)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		protos <- r.Header.Get("X-Forwarded-Proto")
	}))
	defer upstream.Close()

	setup := webNewSetup(t, upstream)
	setup.config.BaseURL = "http://remote.test"
	handler := setup.handler()
	httpCheckStatus(t, "http application", webSend(handler, http.MethodGet, "http://"+webEditorHost+"/", httpMember), http.StatusOK)
	if proto := <-protos; proto != "http" {
		t.Errorf("X-Forwarded-Proto = %q, want http", proto)
	}
	httpCheckStatus(t, "http anonymous navigation", webSend(handler, http.MethodGet, "http://"+webEditorHost+"/", ""), http.StatusUnauthorized)

	setup.config.BaseURL = "https://remote.test"
	setup.config.Identify = nil
	anonymous := setup.handler()
	httpCheckStatus(t, "unidentified cookie", webSend(anonymous, http.MethodPost, "https://"+webEditorHost+"/", httpMember), http.StatusUnauthorized)
	attached := httpAs(httptest.NewRequest(http.MethodGet, "https://"+webEditorHost+"/", nil), httpMember, false)
	httpCheckStatus(t, "caller attached upstream", httpServe(anonymous, attached), http.StatusOK)

	// Without the service or project visibility the origins are unavailable,
	// and without a public host there are none to reach.
	config := transport.WebConfig{PublicHost: "remote.test", BaseURL: "https://remote.test", Identify: webIdentify}
	withoutService := webGateway(transport.New(nil).WithWeb(config))
	httpCheckStatus(t, "no service", webSend(withoutService, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusServiceUnavailable)
	withoutVisibility := webGateway(transport.New(service.New(setup.registry, setup.store, nil, nil, nil)).WithWeb(config))
	httpCheckStatus(t, "no project visibility", webSend(withoutVisibility, http.MethodGet, "https://"+webEditorHost+"/", httpMember), http.StatusServiceUnavailable)
	httpCheckStatus(t, "no project visibility launch", webSend(withoutVisibility, http.MethodGet, "https://remote.test/apps/project/editor/", httpMember), http.StatusServiceUnavailable)
	withoutHost := webGateway(transport.New(setup.svc).WithWeb(transport.WebConfig{BaseURL: "https://remote.test", Identify: webIdentify}))
	if recorder := webSend(withoutHost, http.MethodGet, "https://"+webEditorHost+"/", httpMember); recorder.Body.String() != "PLATFORM" {
		t.Errorf("without a public host the request belongs to the platform: %d %s", recorder.Code, recorder.Body)
	}
	httpCheckStatus(t, "no public host launch", webSend(withoutHost, http.MethodGet, "https://remote.test/apps/project/editor/", httpMember), http.StatusServiceUnavailable)
}

// The launch route only redirects, and only for a running installation the
// caller may open.
func TestWebLaunchRoute(t *testing.T) {
	setup := webNewSetup(t, nil)
	handler := setup.handler()
	for _, tc := range []struct {
		name, method, target, email string
		status                      int
		location                    string
	}{
		{"launch", http.MethodGet, "https://remote.test/apps/project/editor/src/a%2Fb?line=7", httpMember, 302, "https://" + webEditorHost + "/src/a%2Fb?line=7"},
		{"bare launch", http.MethodGet, "https://remote.test/apps/project/editor", httpMember, 302, "https://" + webEditorHost + "/"},
		{"head", http.MethodHead, "https://remote.test/apps/project/editor/", httpMember, 302, "https://" + webEditorHost + "/"},
		{"IDE", http.MethodGet, "https://remote.test/apps/project/code-server/", httpMember, 302, "https://" + webCodeHost + "/"},
		{"read only", http.MethodPost, "https://remote.test/apps/project/editor/", httpMember, 405, ""},
		{"no application", http.MethodGet, "https://remote.test/apps/project", httpMember, 404, ""},
		{"unknown application", http.MethodGet, "https://remote.test/apps/project/missing/", httpMember, 404, ""},
		{"unknown project", http.MethodGet, "https://remote.test/apps/elsewhere/editor/", httpMember, 404, ""},
		{"not a member", http.MethodGet, "https://remote.test/apps/project/editor/", httpOther, 404, ""},
		{"anonymous", http.MethodGet, "https://remote.test/apps/project/editor/", "", 302,
			"https://remote.test/?return_to=" + url.QueryEscape("https://remote.test/apps/project/editor/")},
	} {
		recorder := webSend(handler, tc.method, tc.target, tc.email)
		if recorder.Code != tc.status || recorder.Header().Get("Location") != tc.location {
			t.Errorf("%s: status=%d location=%q", tc.name, recorder.Code, recorder.Header().Get("Location"))
		}
		if tc.status == 302 && tc.email != "" && (recorder.Header().Get("Cache-Control") != "no-store" || recorder.Header().Get("Referrer-Policy") != "no-referrer") {
			t.Errorf("%s: launch headers %v", tc.name, recorder.Header())
		}
		if tc.status == 405 && recorder.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: Allow = %q", tc.name, recorder.Header().Get("Allow"))
		}
	}

	setup.policy.set(coreaccess.ErrDenied)
	httpCheckStatus(t, "IDE denied", webSend(handler, http.MethodGet, "https://remote.test/apps/project/code-server/", httpMember), http.StatusForbidden)
	setup.policy.set(nil)

	setup.store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "installation lookup failure", webSend(handler, http.MethodGet, "https://remote.test/apps/project/editor/", httpMember), http.StatusInternalServerError)
	setup.store.withoutHooks()

	setup.config.BaseURL = "http://remote.test"
	if location := webSend(setup.handler(), http.MethodGet, "http://remote.test/apps/project/editor/", httpMember).Header().Get("Location"); location != "http://"+webEditorHost+"/" {
		t.Errorf("http launch location = %q", location)
	}
}

// A failed workspace access check answers with what kind of failure it was;
// anything that is not a permission answer keeps its details in the log.
func TestWebAccessErrorsMapToStatuses(t *testing.T) {
	upstream := webEchoUpstream(t)
	setup := webNewSetup(t, upstream)
	handler := setup.handler()
	for _, tc := range []struct {
		err  error
		want int
	}{
		{nil, http.StatusOK},
		{coreaccess.ErrActorRequired, http.StatusUnauthorized},
		{coreaccess.ErrDenied, http.StatusForbidden},
		{fmt.Errorf("%w: viewer", coreaccess.ErrRoleNotFound), http.StatusNotFound},
		{coreaccess.ErrRoleInUse, http.StatusConflict},
		{coreaccess.ErrInvalidRole, http.StatusBadRequest},
		{coreaccess.ErrInvalidScope, http.StatusBadRequest},
		{coreaccess.ErrInvalidEffect, http.StatusBadRequest},
		{coreaccess.ErrUnknownPermission, http.StatusBadRequest},
		{coreaccess.ErrUserNotRegistered, http.StatusBadRequest},
		{errors.New("audit store at /var/lib/remote is full"), http.StatusInternalServerError},
	} {
		setup.policy.set(tc.err)
		recorder := webSend(handler, http.MethodGet, "https://"+webCodeHost+"/", httpMember)
		if recorder.Code != tc.want {
			t.Errorf("%v: status = %d, want %d: %s", tc.err, recorder.Code, tc.want, recorder.Body)
		}
		if tc.want == http.StatusInternalServerError && strings.Contains(recorder.Body.String(), "/var/lib") {
			t.Errorf("internal details reached the browser: %s", recorder.Body)
		}
	}
	setup.policy.mu.Lock()
	defer setup.policy.mu.Unlock()
	for _, check := range setup.policy.checks {
		if check.Permission != coreaccess.Key("workspace.ide.open") || check.Scope != coreaccess.ProjectScope("p") {
			t.Fatalf("check = %+v", check)
		}
	}
	if len(setup.policy.checks) != 11 {
		t.Errorf("checks = %d, want one per request", len(setup.policy.checks))
	}
}
