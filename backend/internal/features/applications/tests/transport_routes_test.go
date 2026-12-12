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
)

// httpRoutesSetup holds "db", a containerized database with a port and a
// generated password, and "ui", a browser extension with no container. db1
// is db in project p1, db0 is db installed globally, ui1 is ui in p1, and
// failed is a db copy whose install failed.
type httpRoutesSetup struct {
	registry  *httpRegistry
	store     *httpStore
	installer *httpInstaller
	handler   *transport.Handler
	mux       *http.ServeMux
}

func httpNewRoutesSetup(t *testing.T) *httpRoutesSetup {
	t.Helper()
	scopes := []applications.Scope{applications.ScopeGlobal, applications.ScopeProject}
	registry := httpNewRegistry(
		service.Application{
			ID: "db", Name: "Database", Version: "1", Scopes: scopes, Install: "install.sh",
			Port: service.Port{Internal: 5432, DefaultExternal: 15432},
			Env: []service.EnvVar{
				{Key: "DB_USER", Default: "app"},
				{Key: "DB_PASSWORD", Secret: true, Default: "s3cret"},
			},
			Connection: service.Connection{UserEnv: "DB_USER", PasswordEnv: "DB_PASSWORD"},
		},
		service.Application{ID: "ui", Name: "Extension", Scopes: scopes, UI: &service.ApplicationUI{Entry: "main.js"}},
	)
	env := map[string]string{"DB_USER": "app", "DB_PASSWORD": "s3cret"}
	store := httpNewStore(
		applications.Instance{ID: "db1", ApplicationID: "db", ApplicationVersion: "1", Scope: applications.ScopeProject, ProjectID: "p1",
			ContainerName: "p1-container", InternalPort: 5432, ExternalPort: 15432, Env: env, Status: applications.StatusRunning},
		applications.Instance{ID: "db0", ApplicationID: "db", ApplicationVersion: "1", Scope: applications.ScopeGlobal,
			ContainerName: "futrx-app-db", InternalPort: 5432, ExternalPort: 15433, Env: env, Status: applications.StatusRunning},
		applications.Instance{ID: "ui1", ApplicationID: "ui", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning},
		applications.Instance{ID: "failed", ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusError},
		applications.Instance{ID: "orphan", ApplicationID: "removed-app", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning},
	)
	installer := &httpInstaller{}
	handler := transport.New(service.New(registry, store, installer, nil, nil))
	return &httpRoutesSetup{registry: registry, store: store, installer: installer, handler: handler, mux: httpMux(handler)}
}

// Every route under /api/projects/{id}/applications that is not an
// installation, backend, or socket route.
func TestHTTPProjectApplicationRoutes(t *testing.T) {
	setup := httpNewRoutesSetup(t)
	project := func(method, target, body string) *httptest.ResponseRecorder {
		return httpServeProject(setup.handler, httpRequest(method, target, body, httpMember))
	}

	listed := project(http.MethodGet, "/api/projects/p1/applications", "")
	var views []service.View
	if err := json.Unmarshal(listed.Body.Bytes(), &views); err != nil || listed.Code != http.StatusOK || len(views) != 4 {
		t.Fatalf("list = %d %s (%v)", listed.Code, listed.Body, err)
	}
	if strings.Contains(listed.Body.String(), "s3cret") {
		t.Error("the list exposed a secret")
	}
	if empty := project(http.MethodGet, "/api/projects/p9/applications", ""); empty.Code != http.StatusOK || strings.TrimSpace(empty.Body.String()) != "[]" {
		t.Errorf("empty list = %d %s", empty.Code, empty.Body)
	}

	got := project(http.MethodGet, "/api/projects/p1/applications/db1", "")
	var view service.View
	if err := json.Unmarshal(got.Body.Bytes(), &view); err != nil || got.Code != http.StatusOK || view.ID != "db1" ||
		view.EnvPublic["DB_USER"] != "app" || view.EnvPublic["DB_PASSWORD"] != "" || strings.Contains(got.Body.String(), "s3cret") {
		t.Fatalf("get = %d %s (%v)", got.Code, got.Body, err)
	}

	credentials := project(http.MethodGet, "/api/projects/p1/applications/db1/credentials", "")
	var creds service.Credentials
	if err := json.Unmarshal(credentials.Body.Bytes(), &creds); err != nil || credentials.Code != http.StatusOK ||
		creds.Username != "app" || creds.Password != "s3cret" || creds.LXDHost != "p1-container.lxd" {
		t.Fatalf("credentials = %d %s (%v)", credentials.Code, credentials.Body, err)
	}

	installed := project(http.MethodPost, "/api/projects/p2/applications", `{"applicationId":" ui ","name":"Mine"}`)
	if err := json.Unmarshal(installed.Body.Bytes(), &view); err != nil || installed.Code != http.StatusCreated ||
		view.ApplicationID != "ui" || view.ProjectID != "p2" || view.Name != "Mine" || view.Status != applications.StatusRunning {
		t.Fatalf("install = %d %s (%v)", installed.Code, installed.Body, err)
	}

	stopped := project(http.MethodPost, "/api/projects/p1/applications/db1/stop", "")
	if err := json.Unmarshal(stopped.Body.Bytes(), &view); err != nil || stopped.Code != http.StatusOK || view.Status != applications.StatusStopped {
		t.Fatalf("stop = %d %s (%v)", stopped.Code, stopped.Body, err)
	}
	started := project(http.MethodPost, "/api/projects/p1/applications/db1/start", "")
	if err := json.Unmarshal(started.Body.Bytes(), &view); err != nil || started.Code != http.StatusOK || view.Status != applications.StatusRunning {
		t.Fatalf("start = %d %s (%v)", started.Code, started.Body, err)
	}

	moved := project(http.MethodPut, "/api/projects/p1/applications/db1/port", `{"port":16000}`)
	if err := json.Unmarshal(moved.Body.Bytes(), &view); err != nil || moved.Code != http.StatusOK || view.ExternalPort != 16000 {
		t.Fatalf("port = %d %s (%v)", moved.Code, moved.Body, err)
	}
	if len(setup.installer.exposed) != 1 || setup.installer.exposed[0].Instance.ExternalPort != 16000 {
		t.Errorf("exposed = %+v", setup.installer.exposed)
	}

	for _, tc := range []struct {
		name, method, target, body string
		want                       int
	}{
		{"collection method", http.MethodPut, "/api/projects/p1/applications", "", http.StatusMethodNotAllowed},
		{"install invalid json", http.MethodPost, "/api/projects/p1/applications", "{", http.StatusBadRequest},
		{"install unknown application", http.MethodPost, "/api/projects/p1/applications", `{"applicationId":"missing"}`, http.StatusBadRequest},
		{"install twice", http.MethodPost, "/api/projects/p2/applications", `{"applicationId":"ui"}`, http.StatusConflict},
		{"missing id", http.MethodGet, "/api/projects/p1/applications//start", "", http.StatusBadRequest},
		{"another project's instance", http.MethodGet, "/api/projects/p2/applications/db1", "", http.StatusNotFound},
		{"unknown instance", http.MethodGet, "/api/projects/p1/applications/missing", "", http.StatusNotFound},
		{"instance method", http.MethodPatch, "/api/projects/p1/applications/db1", "", http.StatusMethodNotAllowed},
		{"credentials are read only", http.MethodPost, "/api/projects/p1/applications/db1/credentials", "", http.StatusMethodNotAllowed},
		{"credentials of an unknown application", http.MethodGet, "/api/projects/p1/applications/orphan/credentials", "", http.StatusBadRequest},
		{"start with GET", http.MethodGet, "/api/projects/p1/applications/db1/start", "", http.StatusMethodNotAllowed},
		{"stop with GET", http.MethodGet, "/api/projects/p1/applications/db1/stop", "", http.StatusMethodNotAllowed},
		{"start a failed install", http.MethodPost, "/api/projects/p1/applications/failed/start", "", http.StatusConflict},
		{"port with GET", http.MethodGet, "/api/projects/p1/applications/db1/port", "", http.StatusMethodNotAllowed},
		{"port invalid json", http.MethodPut, "/api/projects/p1/applications/db1/port", "{", http.StatusBadRequest},
		{"port out of range", http.MethodPut, "/api/projects/p1/applications/db1/port", `{"port":0}`, http.StatusBadRequest},
		{"port of a portless application", http.MethodPut, "/api/projects/p1/applications/ui1/port", `{"port":16001}`, http.StatusUnprocessableEntity},
		{"unknown action", http.MethodPost, "/api/projects/p1/applications/db1/restart", "", http.StatusNotFound},
		{"uninstall an unknown application", http.MethodDelete, "/api/projects/p1/applications/orphan", "", http.StatusBadRequest},
	} {
		httpCheckStatus(t, tc.name, project(tc.method, tc.target, tc.body), tc.want)
	}

	removed := project(http.MethodDelete, "/api/projects/p1/applications/ui1", "")
	if removed.Code != http.StatusOK || strings.TrimSpace(removed.Body.String()) != `{"ok":true}` {
		t.Fatalf("uninstall = %d %s", removed.Code, removed.Body)
	}
	if _, ok := setup.store.instance("ui1"); ok {
		t.Error("the uninstalled copy is still recorded")
	}

	// The instance can disappear, or its record become unreadable, between
	// the ownership guard and the action.
	setup.store.failGet(func(call int) bool { return call == 2 }, httpVanished)
	httpCheckStatus(t, "vanished", project(http.MethodGet, "/api/projects/p1/applications/db1", ""), http.StatusNotFound)
	setup.store.failGet(func(call int) bool { return call == 2 }, errors.New("store offline"))
	httpCheckStatus(t, "unreadable", project(http.MethodGet, "/api/projects/p1/applications/db1", ""), http.StatusInternalServerError)
	setup.store.failGet(func(call int) bool { return true }, errors.New("store offline"))
	httpCheckStatus(t, "ownership guard failure", project(http.MethodGet, "/api/projects/p1/applications/db1", ""), http.StatusInternalServerError)
	setup.store.withoutHooks()

	setup.store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "list failure", project(http.MethodGet, "/api/projects/p1/applications", ""), http.StatusInternalServerError)
	setup.store.withoutHooks()

	unavailable := transport.New(nil)
	httpCheckStatus(t, "no service", httpServeProject(unavailable, httpRequest(http.MethodGet, "/api/projects/p1/applications", "", httpMember)), http.StatusServiceUnavailable)
	withoutRuntime := transport.New(service.New(setup.registry, setup.store, nil, nil, nil))
	httpCheckStatus(t, "start without a container runtime",
		httpServeProject(withoutRuntime, httpRequest(http.MethodPost, "/api/projects/p1/applications/db1/start", "", httpMember)), http.StatusServiceUnavailable)
}

// The global collection and instances are administration.
func TestHTTPGlobalApplicationRoutes(t *testing.T) {
	setup := httpNewRoutesSetup(t)
	global := func(method, target, body, email string) *httptest.ResponseRecorder {
		return httpServe(setup.mux, httpRequest(method, target, body, email))
	}

	listed := global(http.MethodGet, "/api/applications", "", httpAdmin)
	var views []service.View
	if err := json.Unmarshal(listed.Body.Bytes(), &views); err != nil || listed.Code != http.StatusOK || len(views) != 1 || views[0].ID != "db0" {
		t.Fatalf("list = %d %s (%v)", listed.Code, listed.Body, err)
	}
	installed := global(http.MethodPost, "/api/applications", `{"applicationId":"ui"}`, httpAdmin)
	var view service.View
	if err := json.Unmarshal(installed.Body.Bytes(), &view); err != nil || installed.Code != http.StatusCreated || view.Scope != applications.ScopeGlobal {
		t.Fatalf("install = %d %s (%v)", installed.Code, installed.Body, err)
	}
	stopped := global(http.MethodPost, "/api/applications/db0/stop", "", httpAdmin)
	if err := json.Unmarshal(stopped.Body.Bytes(), &view); err != nil || stopped.Code != http.StatusOK || view.ID != "db0" || view.Status != applications.StatusStopped {
		t.Fatalf("stop = %d %s (%v)", stopped.Code, stopped.Body, err)
	}

	for _, tc := range []struct {
		name, method, target, body, email string
		want                              int
	}{
		{"member lists", http.MethodGet, "/api/applications", "", httpMember, http.StatusForbidden},
		{"anonymous lists", http.MethodGet, "/api/applications", "", "", http.StatusUnauthorized},
		{"member installs", http.MethodPost, "/api/applications", `{"applicationId":"ui"}`, httpMember, http.StatusForbidden},
		{"collection method", http.MethodDelete, "/api/applications", "", httpAdmin, http.StatusMethodNotAllowed},
		{"member reads an instance", http.MethodGet, "/api/applications/db0", "", httpMember, http.StatusForbidden},
		{"admin reads an instance", http.MethodGet, "/api/applications/db0", "", httpAdmin, http.StatusOK},
		{"admin reads credentials", http.MethodGet, "/api/applications/db0/credentials", "", httpAdmin, http.StatusOK},
		{"a project instance is not global", http.MethodGet, "/api/applications/db1", "", httpAdmin, http.StatusNotFound},
		{"unknown instance", http.MethodGet, "/api/applications/missing", "", httpAdmin, http.StatusNotFound},
		{"missing id", http.MethodGet, "/api/applications/", "", httpAdmin, http.StatusBadRequest},
	} {
		httpCheckStatus(t, tc.name, global(tc.method, tc.target, tc.body, tc.email), tc.want)
	}

	setup.store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "list failure", global(http.MethodGet, "/api/applications", "", httpAdmin), http.StatusInternalServerError)

	unavailable := httpMux(transport.New(nil))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		httpCheckStatus(t, "no service "+method, httpServe(unavailable, httpRequest(method, "/api/applications", "", httpAdmin)), http.StatusServiceUnavailable)
	}
	httpCheckStatus(t, "no service instance", httpServe(unavailable, httpRequest(http.MethodGet, "/api/applications/db0", "", httpAdmin)), http.StatusServiceUnavailable)
	// The install route itself also refuses without a service, before reading
	// the body.
	httpCheckStatus(t, "no service project install", httpServeProject(transport.New(nil),
		httpRequest(http.MethodPost, "/api/projects/p1/applications", `{"applicationId":"ui"}`, httpMember)), http.StatusServiceUnavailable)
}
