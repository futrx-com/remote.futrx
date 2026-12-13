package tests

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// httpBackendSetup is a service with backend hosting: "kv" ships a backend
// every registered user may call, "locked" one only administrators may call,
// and "plain" none. pinst is kv in project p1, ginst is kv installed globally.
type httpBackendSetup struct {
	registry *httpRegistry
	store    *httpStore
	host     *httpBackendHost
	handler  *transport.Handler
	mux      *http.ServeMux
}

func httpNewBackendSetup(t *testing.T) *httpBackendSetup {
	t.Helper()
	scopes := []applications.Scope{applications.ScopeGlobal, applications.ScopeProject}
	registry := httpNewRegistry(
		service.Application{ID: "kv", Name: "KV", Scopes: scopes, Backend: &service.ApplicationBackend{}},
		service.Application{ID: "locked", Name: "Locked", Scopes: scopes,
			Backend: &service.ApplicationBackend{Access: applications.BackendAccessAdmin}},
		service.Application{ID: "plain", Name: "Plain", Scopes: scopes},
	)
	store := httpNewStore(
		applications.Instance{ID: "pinst", ApplicationID: "kv", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning},
		applications.Instance{ID: "ginst", ApplicationID: "kv", Scope: applications.ScopeGlobal, Status: applications.StatusRunning},
		applications.Instance{ID: "plocked", ApplicationID: "locked", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning},
		applications.Instance{ID: "pplain", ApplicationID: "plain", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning},
		applications.Instance{ID: "pstopped", ApplicationID: "kv", Scope: applications.ScopeProject, ProjectID: "p2", Status: applications.StatusStopped},
	)
	host := &httpBackendHost{response: api.Text(http.StatusOK, "ok")}
	handler := transport.New(service.New(registry, store, nil, nil, nil, service.WithBackendHost(host)))
	return &httpBackendSetup{registry: registry, store: store, host: host, handler: handler, mux: httpMux(handler)}
}

// The backend prefix has to be recognised exactly: too loose and an instance
// named "backendish" routes to a backend, too strict and nested routes break.
func TestIsBackendPath(t *testing.T) {
	setup := httpNewBackendSetup(t)
	for _, tc := range []struct {
		action string
		path   string
		want   bool
	}{
		{"backend", "", true},
		{"backend/", "", true},
		{"backend/health", "health", true},
		{"backend/kv/greeting", "kv/greeting", true},
		{"backendish", "", false},
		{"credentials", "", false},
		{"start", "", false},
		{"", "", false},
	} {
		setup.host.reset()
		target := "/api/projects/p1/applications/pinst"
		if tc.action != "" {
			target += "/" + tc.action
		}
		recorder := httpServeProject(setup.handler, httpRequest(http.MethodGet, target, "", httpMember))
		ensured, called, last := setup.host.seen()
		reached := ensured+called > 0
		path := ""
		if called > 0 {
			path = last.Path
		}
		if reached != tc.want || path != tc.path {
			t.Errorf("%q reached the backend = %v with path %q (status %d); want %v with %q",
				tc.action, reached, path, recorder.Code, tc.want, tc.path)
		}
		// A bare prefix is the describe route; anything deeper is a call.
		if tc.want && (tc.path == "") != (ensured == 1 && called == 0) {
			t.Errorf("%q: describes=%d calls=%d", tc.action, ensured, called)
		}
	}
}

// A backend is told who the caller is; it is not given the means to become
// them. Forwarding the session cookie would hand every backend the ability to
// act as the signed-in user against the rest of the API.
func TestForwardableHeadersWithholdsCredentials(t *testing.T) {
	setup := httpNewBackendSetup(t)
	request := httpRequest(http.MethodPost, "/api/projects/p1/applications/pinst/backend/echo?x=1", `{"a":1}`, httpMember)
	for name, values := range map[string][]string{
		"Cookie":            {"session=secret"},
		"Authorization":     {"Bearer token"},
		"Connection":        {"keep-alive"},
		"Transfer-Encoding": {"chunked"},
		"Content-Type":      {"application/json"},
		"X-Request-Id":      {"abc"},
	} {
		request.Header[name] = values
	}
	if recorder := httpServeProject(setup.handler, request); recorder.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", recorder.Code, recorder.Body)
	}
	_, called, sent := setup.host.seen()
	if called != 1 {
		t.Fatalf("backend calls = %d, want 1", called)
	}
	forwarded := sent.Headers
	for _, withheld := range []string{"Cookie", "Authorization", "Connection", "Transfer-Encoding"} {
		if _, present := forwarded[withheld]; present {
			t.Errorf("%s was forwarded to the backend", withheld)
		}
	}
	if got := forwarded["Content-Type"]; len(got) != 1 || got[0] != "application/json" {
		t.Errorf("Content-Type = %v, want it forwarded", got)
	}
	if got := forwarded["X-Request-Id"]; len(got) != 1 {
		t.Errorf("X-Request-Id = %v, want it forwarded", got)
	}
	// The caller is what the service stamps, never what the browser sent.
	if sent.Caller.Email != httpMember || sent.Caller.IsAdmin || sent.Method != http.MethodPost ||
		sent.Path != "echo" || sent.QueryValue("x") != "1" || string(sent.Body) != `{"a":1}` || sent.Agent != nil {
		t.Errorf("forwarded request = %+v", sent)
	}
}

// A backend's response is same-origin with the SPA, so it must not be able to
// write the session or have its body reinterpreted by the browser.
func TestWriteBackendResponseSanitizesHeaders(t *testing.T) {
	setup := httpNewBackendSetup(t)
	setup.host.response = api.Response{
		Status: http.StatusCreated,
		Headers: map[string][]string{
			"Content-Type":      {"application/json; charset=utf-8"},
			"Set-Cookie":        {"session=hijacked"},
			"Connection":        {"close"},
			"Content-Length":    {"999"},
			"Cache-Control":     {"no-store"},
			"X-Backend-Verdict": {"ok"},
		},
		Body: []byte(`{"ok":true}`),
	}
	recorder := httpServeProject(setup.handler, httpRequest(http.MethodGet, "/api/projects/p1/applications/pinst/backend/state", "", httpMember))
	result := recorder.Result()
	defer result.Body.Close()

	if result.StatusCode != http.StatusCreated {
		t.Errorf("status = %d", result.StatusCode)
	}
	for _, dropped := range []string{"Set-Cookie", "Connection", "Content-Length"} {
		if value := result.Header.Get(dropped); value != "" {
			t.Errorf("%s survived as %q", dropped, value)
		}
	}
	if result.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("the response is sniffable")
	}
	for header, want := range map[string]string{
		"Content-Type":      "application/json; charset=utf-8",
		"Cache-Control":     "no-store",
		"X-Backend-Verdict": "ok",
	} {
		if got := result.Header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if recorder.Body.String() != `{"ok":true}` {
		t.Errorf("body = %q", recorder.Body)
	}
}

// A backend that answers with nothing still has to produce a valid response,
// and one that cannot be executed by the browser.
func TestWriteBackendResponseDefaults(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		want   int
	}{
		{"unset status", 0, http.StatusOK},
		{"nonsense status", 42, http.StatusOK},
		{"backend error", http.StatusBadGateway, http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(t *testing.T, recorder *httptest.ResponseRecorder) {
				t.Helper()
				if recorder.Code != tc.want {
					t.Errorf("status = %d, want %d", recorder.Code, tc.want)
				}
				if got := recorder.Header().Get("Content-Type"); got != "application/octet-stream" {
					t.Errorf("Content-Type = %q, want a non-executable default", got)
				}
				if got := recorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
					t.Errorf("X-Content-Type-Options = %q", got)
				}
			}
			// A browser's call through the backend route.
			setup := httpNewBackendSetup(t)
			setup.host.response = api.Response{Status: tc.status}
			check(t, httpServeProject(setup.handler, httpRequest(http.MethodGet, "/api/projects/p1/applications/pinst/backend/x", "", httpMember)))
			// An agent's call, whose response is written the same way.
			stub := &httpAgentApplicationStub{response: &api.Response{Status: tc.status}}
			mux := http.NewServeMux()
			transport.NewAgentHandler(stub).RegisterRoutes(mux)
			request := httptest.NewRequest(http.MethodGet, "/agent-api/applications/kv/x", nil)
			request.Header.Set("Authorization", "Bearer grant")
			check(t, httpServe(mux, request))
		})
	}
}

// httpBrokenBody is a request body that cannot be read.
type httpBrokenBody struct{}

func (httpBrokenBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

// Every answer of a project backend route: who may call, what is forwarded,
// and how the service's refusals reach the browser.
func TestHTTPProjectBackendRoute(t *testing.T) {
	setup := httpNewBackendSetup(t)
	serve := func(method, target, email string) *httptest.ResponseRecorder {
		return httpServeProject(setup.handler, httpRequest(method, target, "", email))
	}

	describe := serve(http.MethodGet, "/api/projects/p1/applications/pinst/backend", httpMember)
	var descriptor service.BackendDescriptor
	if err := json.Unmarshal(describe.Body.Bytes(), &descriptor); err != nil || describe.Code != http.StatusOK ||
		descriptor.InstanceID != "pinst" || descriptor.ApplicationID != "kv" || descriptor.Descriptor.Name != "KV" ||
		descriptor.Access != applications.BackendAccessRegistered || descriptor.TimeoutMS != applications.DefaultBackendTimeoutMS {
		t.Fatalf("describe = %d %s (%v)", describe.Code, describe.Body, err)
	}

	for _, tc := range []struct {
		name, method, target, email string
		want                        int
	}{
		{"describe is read only", http.MethodPost, "/api/projects/p1/applications/pinst/backend", httpMember, http.StatusMethodNotAllowed},
		{"anonymous", http.MethodGet, "/api/projects/p1/applications/pinst/backend/x", "", http.StatusUnauthorized},
		{"anonymous describe", http.MethodGet, "/api/projects/p1/applications/pinst/backend", "", http.StatusUnauthorized},
		{"no backend", http.MethodGet, "/api/projects/p1/applications/pplain/backend", httpMember, http.StatusNotFound},
		{"no backend call", http.MethodGet, "/api/projects/p1/applications/pplain/backend/x", httpMember, http.StatusNotFound},
		{"administrators only", http.MethodGet, "/api/projects/p1/applications/plocked/backend/x", httpMember, http.StatusForbidden},
		{"administrator", http.MethodGet, "/api/projects/p1/applications/plocked/backend/x", httpAdmin, http.StatusOK},
		{"stopped", http.MethodGet, "/api/projects/p2/applications/pstopped/backend/x", httpMember, http.StatusConflict},
		{"another project's instance", http.MethodGet, "/api/projects/p2/applications/pinst/backend/x", httpMember, http.StatusNotFound},
	} {
		httpCheckStatus(t, tc.name, serve(tc.method, tc.target, tc.email), tc.want)
	}

	unreadable := httpAs(httptest.NewRequest(http.MethodPost, "/api/projects/p1/applications/pinst/backend/x", httpBrokenBody{}), httpMember, false)
	httpCheckStatus(t, "unreadable body", httpServeProject(setup.handler, unreadable), http.StatusBadRequest)

	setup.host.err = errors.New("backend crashed")
	httpCheckStatus(t, "backend failure", serve(http.MethodGet, "/api/projects/p1/applications/pinst/backend/x", httpMember), http.StatusInternalServerError)
	httpCheckStatus(t, "describe failure", serve(http.MethodGet, "/api/projects/p1/applications/pinst/backend", httpMember), http.StatusInternalServerError)
}

// Calling a global instance's backend is the one global route a signed-in
// user who is not an administrator reaches; managing the instance is not.
func TestHTTPGlobalBackendRoute(t *testing.T) {
	setup := httpNewBackendSetup(t)
	for _, tc := range []struct {
		name, method, target, email string
		want                        int
	}{
		{"member calls", http.MethodGet, "/api/applications/ginst/backend/x", httpMember, http.StatusOK},
		{"member describes", http.MethodGet, "/api/applications/ginst/backend", httpMember, http.StatusOK},
		{"member manages", http.MethodGet, "/api/applications/ginst/credentials", httpMember, http.StatusForbidden},
		{"anonymous", http.MethodGet, "/api/applications/ginst/backend/x", "", http.StatusUnauthorized},
		{"project instance", http.MethodGet, "/api/applications/pinst/backend/x", httpMember, http.StatusNotFound},
		{"unknown instance", http.MethodGet, "/api/applications/missing/backend/x", httpMember, http.StatusNotFound},
		{"missing id", http.MethodGet, "/api/applications/%20/backend", httpMember, http.StatusBadRequest},
	} {
		httpCheckStatus(t, tc.name, httpServe(setup.mux, httpRequest(tc.method, tc.target, "", tc.email)), tc.want)
	}

	setup.store.failGet(func(int) bool { return true }, errors.New("store offline"))
	httpCheckStatus(t, "store failure", httpServe(setup.mux, httpRequest(http.MethodGet, "/api/applications/ginst/backend/x", "", httpMember)), http.StatusInternalServerError)

	unavailable := httpMux(transport.New(nil))
	httpCheckStatus(t, "no service", httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/ginst/backend/x", "", httpMember)), http.StatusServiceUnavailable)
	httpCheckStatus(t, "no service anonymous", httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/ginst/backend/x", "", "")), http.StatusUnauthorized)

	// Without a backend host, every backend reports the feature unavailable.
	withoutHost := httpMux(transport.New(service.New(setup.registry, setup.store.withoutHooks(), nil, nil, nil)))
	recorder := httpServe(withoutHost, httpRequest(http.MethodGet, "/api/applications/ginst/backend/x", "", httpMember))
	if recorder.Code != http.StatusServiceUnavailable || !strings.Contains(recorder.Body.String(), "unavailable") {
		t.Errorf("no backend host: %d %s", recorder.Code, recorder.Body)
	}
}
