package transport

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	"github.com/futrx-com/remote.futrx.com/internal/service"
)

func TestIntegratedCompositionPreservesRoutesAndRemovesHostShell(t *testing.T) {
	h, err := NewHTTPHandler(Dependencies{Static: fstest.MapFS{}, DataDir: t.TempDir(), PublicHostname: "remote.test"})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/sessions", "/api/sessions/create", "/api/sessions/test/send", "/ws", "/ws/terminal", "/api/schedules"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			r := httptest.NewRequest(method, "https://remote.test"+path, nil)
			r.Header.Set("Origin", "https://remote.test")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 404 && w.Code != 405 {
				t.Fatalf("removed %s %s: %d %s", method, path, w.Code, w.Body)
			}
		}
	}
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/api/admin/email", 401}, {"/agent-api/applications/scheduled-tasks/tasks", 503},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "https://remote.test"+tc.path, nil))
		if w.Code != tc.want {
			t.Fatalf("supported %s: %d %s", tc.path, w.Code, w.Body)
		}
	}
}

func TestProjectSharesReportUnavailableWithoutStore(t *testing.T) {
	repo, err := projectstorage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{}, nil, nil)
	project, err := projects.Create(
		permission.ContextWithSystemActor(context.Background()), projectservice.CreateInput{Name: "No Shares"}, "owner@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	handler := sharesRouter(t, projects, nil)

	sharesRequest(
		t, handler, http.MethodGet,
		"/api/projects/"+string(project.ID)+"/shares", "", http.StatusServiceUnavailable,
	)
}

func sharesRequest(
	t *testing.T,
	handler http.Handler,
	method, path, body string,
	wantStatus int,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = sharesPublicHostname
	req.Header.Set("Origin", "https://"+sharesPublicHostname)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d, want %d; body=%s", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	return rec
}

const sharesPublicHostname = "remote.example.test"

func sharesRouter(t *testing.T, projects *projectservice.Service, shares *projectshareservice.Service) http.Handler {
	t.Helper()
	h, err := NewHTTPHandler(Dependencies{
		Services:       service.Services{Projects: projects, Shares: shares},
		Static:         fstest.MapFS{},
		DataDir:        t.TempDir(),
		PublicHostname: sharesPublicHostname,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}
