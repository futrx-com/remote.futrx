package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projectshareservice "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
	projectsharestorage "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/storage"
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

func TestProjectSharesLifecycle(t *testing.T) {
	handler, project := newSharesProjectHandler(t)
	base := "/api/projects/" + string(project.ID) + "/shares"

	sharesRequest(t, handler, http.MethodGet, "/api/projects/ffffffff/shares", "", http.StatusNotFound)

	created := decodeShare(t, sharesRequest(t, handler, http.MethodPost, base,
		`{"port":3000,"ttlHours":168,"label":"client demo"}`, http.StatusCreated))

	wantPrefix := "https://" + project.Slug + "--3000.dev." + sharesPublicHostname + "/?share="
	if !strings.HasPrefix(created.URL, wantPrefix) {
		t.Fatalf("url = %q, want prefix %q", created.URL, wantPrefix)
	}
	token := strings.TrimPrefix(created.URL, wantPrefix)
	if len(token) < 43 {
		t.Fatalf("token in url = %q, want a full-entropy token", token)
	}
	if created.ExpiresAt-created.CreatedAt != 168*60*60*1000 {
		t.Fatalf("lifetime = %d ms, want 168h", created.ExpiresAt-created.CreatedAt)
	}

	listed := decodeShares(t, sharesRequest(t, handler, http.MethodGet, base, "", http.StatusOK))
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("list = %#v, want the created link", listed)
	}
	if listed[0].URL != "" {
		t.Fatalf("list exposed a url (%q); the token must be shown only once", listed[0].URL)
	}

	sharesRequest(t, handler, http.MethodDelete, base+"/"+created.ID, "", http.StatusOK)

	listed = decodeShares(t, sharesRequest(t, handler, http.MethodGet, base, "", http.StatusOK))
	if len(listed) != 0 {
		t.Fatalf("list after revoke = %#v, want empty", listed)
	}
	sharesRequest(t, handler, http.MethodDelete, base+"/"+created.ID, "", http.StatusNotFound)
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

type shareResponse struct {
	ID        string
	URL       string
	CreatedAt int64
	ExpiresAt int64
}

func decodeShare(t *testing.T, rec *httptest.ResponseRecorder) shareResponse {
	t.Helper()
	var out shareResponse
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode share: %v", err)
	}
	return out
}

func decodeShares(t *testing.T, rec *httptest.ResponseRecorder) []shareResponse {
	t.Helper()
	var out []shareResponse
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatalf("decode shares: %v", err)
	}
	return out
}

const sharesPublicHostname = "remote.example.test"

func newSharesProjectHandler(t *testing.T) (http.Handler, projectservice.Meta) {
	t.Helper()
	dataDir := t.TempDir()
	repo, err := projectstorage.NewWithWorkspaceRoot(dataDir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{}, nil, nil)
	project, err := projects.Create(
		permission.ContextWithSystemActor(context.Background()), projectservice.CreateInput{Name: "Share Project"}, "owner@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	shareStore, err := projectsharestorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	handler := sharesRouter(t, projects, projectshareservice.New(shareStore, projects))
	return handler, project
}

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
