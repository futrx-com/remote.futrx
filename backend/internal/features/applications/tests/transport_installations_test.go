package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
)

func TestProjectInstallationReturnsAcceptedAndKeepsScopeBoundaries(t *testing.T) {
	app := service.Application{ID: "test-ui", Name: "Test", Scopes: []applications.Scope{applications.ScopeProject, applications.ScopeGlobal}}
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(httpNewRegistry(app), store, nil, nil, nil)
	handler := transport.New(svc)
	post := httptest.NewRequest(http.MethodPost, "/api/projects/p1/applications/installations", strings.NewReader(`{"applicationId":"test-ui"}`))
	accepted := httptest.NewRecorder()
	handler.HandleProject(accepted, post, "p1", []string{"p1", "applications", "installations"})
	if accepted.Code != http.StatusAccepted {
		t.Fatalf("install status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	var started service.InstallRun
	if err := json.Unmarshal(accepted.Body.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if started.State != "running" || started.Scope != applications.ScopeProject || started.ProjectID != "p1" {
		t.Fatalf("accepted=%+v", started)
	}
	for _, project := range []string{"p1", "p2"} {
		request := httptest.NewRequest(http.MethodGet, "/api/projects/"+project+"/applications/installations", nil)
		response := httptest.NewRecorder()
		handler.HandleProject(response, request, project, []string{project, "applications", "installations"})
		if response.Code != http.StatusOK {
			t.Fatalf("status=%d", response.Code)
		}
		var runs []service.InstallRun
		if err := json.Unmarshal(response.Body.Bytes(), &runs); err != nil {
			t.Fatal(err)
		}
		if project == "p2" && len(runs) != 0 {
			t.Fatalf("cross-project log exposed: %s", response.Body.String())
		}
		if project == "p1" && (len(runs) != 1 || runs[0].ID != started.ID) {
			t.Fatal("owner cannot read installation")
		}
	}
	removed := httptest.NewRecorder()
	handler.HandleProject(removed, httptest.NewRequest(http.MethodGet, "/api/projects/p1/applications/installations/test-ui", nil), "p1", []string{"p1", "applications", "installations/test-ui"})
	if removed.Code != http.StatusNotFound {
		t.Fatalf("removed single-run endpoint status=%d", removed.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for ctx.Err() == nil {
		runs, err := svc.Installations(ctx, applications.ScopeProject, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 1 && runs[0].State == "succeeded" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("UI-only installation did not complete")
}

func TestGlobalInstallationEndpointsRequireAuthentication(t *testing.T) {
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mux := httpMux(transport.New(service.New(httpNewRegistry(), store, nil, nil, nil)))
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(method, "/api/applications/installations", nil))
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated %s=%d", method, response.Code)
		}
	}
}

// Global installations are administration: only an administrator follows or
// starts them, and every answer is uncacheable.
func TestHTTPGlobalInstallationRoutes(t *testing.T) {
	app := service.Application{ID: "test-ui", Name: "Test", Scopes: []applications.Scope{applications.ScopeGlobal}}
	store := httpNewStore()
	mux := httpMux(transport.New(service.New(httpNewRegistry(app), store, nil, nil, nil)))
	const route = "/api/applications/installations"

	listed := httpServe(mux, httpRequest(http.MethodGet, route, "", httpAdmin))
	if listed.Code != http.StatusOK || strings.TrimSpace(listed.Body.String()) != "[]" || listed.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("list = %d %q %v", listed.Code, listed.Body, listed.Header())
	}
	for _, tc := range []struct {
		name, method, body, email string
		want                      int
	}{
		{"member", http.MethodGet, "", httpMember, http.StatusForbidden},
		{"invalid json", http.MethodPost, "{", httpAdmin, http.StatusBadRequest},
		{"unknown application", http.MethodPost, `{"applicationId":"missing"}`, httpAdmin, http.StatusBadRequest},
		{"port out of range", http.MethodPost, `{"applicationId":"test-ui","externalPort":70000}`, httpAdmin, http.StatusBadRequest},
		{"started", http.MethodPost, `{"applicationId":" test-ui "}`, httpAdmin, http.StatusAccepted},
		{"single runs are gone", http.MethodDelete, "", httpAdmin, http.StatusNotFound},
	} {
		httpCheckStatus(t, tc.name, httpServe(mux, httpRequest(tc.method, route, tc.body, tc.email)), tc.want)
	}

	store.failLists(errors.New("store offline"))
	httpCheckStatus(t, "list failure", httpServe(mux, httpRequest(http.MethodGet, route, "", httpAdmin)), http.StatusInternalServerError)
	httpCheckStatus(t, "no service", httpServe(httpMux(transport.New(nil)), httpRequest(http.MethodGet, route, "", httpAdmin)), http.StatusServiceUnavailable)

	project := transport.New(service.New(httpNewRegistry(app), httpNewStore(), nil, nil, nil))
	httpCheckStatus(t, "project invalid json",
		httpServeProject(project, httpRequest(http.MethodPost, "/api/projects/p1/applications/installations", "[", httpMember)), http.StatusBadRequest)
	httpCheckStatus(t, "project scope refused",
		httpServeProject(project, httpRequest(http.MethodPost, "/api/projects/p1/applications/installations", `{"applicationId":"test-ui"}`, httpMember)), http.StatusBadRequest)
}
