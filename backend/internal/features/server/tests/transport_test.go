package tests

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/transport"
)

// newUpdateMux mounts the handler over a real service with host.
func newUpdateMux(t *testing.T, currentVersion string, host *fakeHost) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	transport.New(newTestService(currentVersion, "/opt/x", t.TempDir(), host)).RegisterRoutes(mux)
	return mux
}

// serve sends one request, carrying caller as the auth middleware would
// record it, or no caller when caller is nil.
func serve(mux *http.ServeMux, caller *coreaccess.Caller, method, target, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if caller != nil {
		request = request.WithContext(coretransport.WithCaller(request.Context(), *caller))
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

// errorMessage decodes the {"error": ...} body every failed request answers.
func errorMessage(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body %q: %v", recorder.Body, err)
	}
	return body.Error
}

func TestReleaseNotesRequiresAdminAndGet(t *testing.T) {
	host := &fakeHost{notesBody: "## Fixes"}
	mux := newUpdateMux(t, "0.25.0", host)
	for _, tc := range []struct {
		name    string
		caller  *coreaccess.Caller
		method  string
		want    int
		message string
	}{
		{"not signed in", nil, http.MethodGet, http.StatusUnauthorized, "authentication required"},
		{"member", &member, http.MethodGet, http.StatusForbidden, "admin only"},
		{"wrong method", &member, http.MethodPost, http.StatusMethodNotAllowed, "method not allowed"},
		{"wrong method, not signed in", nil, http.MethodPost, http.StatusMethodNotAllowed, "method not allowed"},
	} {
		recorder := serve(mux, tc.caller, tc.method, "/api/admin/update/release-notes?tag=0.25.1", "")
		if recorder.Code != tc.want || errorMessage(t, recorder) != tc.message {
			t.Errorf("%s: %s = %d %s, want %d %q", tc.name, tc.method, recorder.Code, recorder.Body, tc.want, tc.message)
		}
	}
	if host.notesCalls != 0 {
		t.Fatalf("notes read %d times for refused requests", host.notesCalls)
	}
}

func TestReleaseNotesRoute(t *testing.T) {
	host := &fakeHost{notesBody: "## Fixes"}
	mux := newUpdateMux(t, "0.25.0", host)

	recorder := serve(mux, &admin, http.MethodGet, "/api/admin/update/release-notes?tag=0.25.1", "")
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != `{"tag":"0.25.1","body":"## Fixes"}` {
		t.Fatalf("notes = %d %s", recorder.Code, recorder.Body)
	}

	recorder = serve(mux, &admin, http.MethodGet, "/api/admin/update/release-notes?tag=main", "")
	if recorder.Code != http.StatusBadRequest || errorMessage(t, recorder) != "invalid release tag" {
		t.Fatalf("invalid tag = %d %s, want 400", recorder.Code, recorder.Body)
	}

	host.notesErr = errors.New("could not read the release commit notes")
	recorder = serve(mux, &admin, http.MethodGet, "/api/admin/update/release-notes?tag=0.25.1", "")
	if recorder.Code != http.StatusBadGateway || errorMessage(t, recorder) != "could not read the release commit notes" {
		t.Fatalf("notes failure = %d %s, want 502", recorder.Code, recorder.Body)
	}
}

// TestUpdateRoutesRefuseBeforeActing checks every route's method, sign-in,
// and administrator gates, in that order, and that a refused request never
// reaches origin or starts an update.
func TestUpdateRoutesRefuseBeforeActing(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	mux := newUpdateMux(t, "0.1", host)
	for _, route := range []struct {
		path, method, wrongMethod string
	}{
		{"/api/admin/update/status", http.MethodGet, http.MethodPost},
		{"/api/admin/update/check", http.MethodPost, http.MethodGet},
		{"/api/admin/update/apply", http.MethodPost, http.MethodGet},
	} {
		for _, tc := range []struct {
			name    string
			caller  *coreaccess.Caller
			method  string
			body    string
			want    int
			message string
		}{
			{"wrong method", &admin, route.wrongMethod, "", http.StatusMethodNotAllowed, "method not allowed"},
			{"wrong method, member", &member, route.wrongMethod, "", http.StatusMethodNotAllowed, "method not allowed"},
			{"not signed in", nil, route.method, "", http.StatusUnauthorized, "authentication required"},
			{"member", &member, route.method, "", http.StatusForbidden, "admin only"},
			// A non-administrator is refused before their body is read.
			{"member, malformed body", &member, route.method, "{", http.StatusForbidden, "admin only"},
		} {
			recorder := serve(mux, tc.caller, tc.method, route.path, tc.body)
			if recorder.Code != tc.want || errorMessage(t, recorder) != tc.message {
				t.Errorf("%s %s (%s) = %d %s, want %d %q", tc.method, route.path, tc.name, recorder.Code, recorder.Body, tc.want, tc.message)
			}
		}
	}
	if host.tagsCalls != 0 || len(host.started) != 0 {
		t.Fatalf("refused requests reached origin %d times and started %v", host.tagsCalls, host.started)
	}
}

func TestStatusCheckAndApplyRoutes(t *testing.T) {
	host := &fakeHost{tags: []string{"0.1", "0.2"}, pid: 4242, alive: true}
	mux := newUpdateMux(t, "0.1", host)

	recorder := serve(mux, &admin, http.MethodGet, "/api/admin/update/status", "")
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != `{"currentVersion":"0.1"}` {
		t.Fatalf("status = %d %s", recorder.Code, recorder.Body)
	}

	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/check", "")
	var checked service.Status
	if err := json.Unmarshal(recorder.Body.Bytes(), &checked); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("check = %d %s (%v)", recorder.Code, recorder.Body, err)
	}
	if checked.LastCheck == nil || !checked.LastCheck.UpdateAvailable || checked.LastCheck.LatestTag != "0.2" ||
		checked.LastCheck.UpdateKind != "infrastructure" || checked.LastCheck.CheckedAt == 0 {
		t.Fatalf("check = %s", recorder.Body)
	}

	// Malformed JSON from an administrator is a bad request.
	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", "{")
	if recorder.Code != http.StatusBadRequest || errorMessage(t, recorder) != "invalid request" {
		t.Fatalf("malformed apply = %d %s, want 400", recorder.Code, recorder.Body)
	}
	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", `{"tag":"0.9"}`)
	if recorder.Code != http.StatusBadRequest || errorMessage(t, recorder) != "tag does not exist on origin: 0.9" {
		t.Fatalf("unknown tag = %d %s, want 400", recorder.Code, recorder.Body)
	}

	// An empty body selects the newest release.
	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", "")
	var applied map[string]json.RawMessage
	if err := json.Unmarshal(recorder.Body.Bytes(), &applied); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("apply = %d %s (%v)", recorder.Code, recorder.Body, err)
	}
	var run server.RunStatus
	if err := json.Unmarshal(applied["run"], &run); err != nil {
		t.Fatalf("apply run %s: %v", applied["run"], err)
	}
	if run.State != "running" || run.Target != "0.2" || run.StartedBy != "admin@example.com" || run.UpdateKind != "infrastructure" {
		t.Fatalf("apply run = %s", applied["run"])
	}
	if len(host.started) != 1 || host.started[0] != "0.2" {
		t.Fatalf("started = %v, want [0.2]", host.started)
	}

	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", `{"tag":"0.2"}`)
	if recorder.Code != http.StatusConflict || errorMessage(t, recorder) != "an update is already running" {
		t.Fatalf("second apply = %d %s, want 409", recorder.Code, recorder.Body)
	}
}

func TestApplyRouteReportsNoReleaseAndOriginFailures(t *testing.T) {
	host := &fakeHost{tags: []string{"nightly"}}
	mux := newUpdateMux(t, "0.1", host)
	recorder := serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", "{}")
	if recorder.Code != http.StatusBadRequest || errorMessage(t, recorder) != "no release tags found on origin" {
		t.Fatalf("no releases = %d %s, want 400", recorder.Code, recorder.Body)
	}

	host.tagsErr = errors.New("git ls-remote: unreachable")
	recorder = serve(mux, &admin, http.MethodPost, "/api/admin/update/apply", "")
	if recorder.Code != http.StatusInternalServerError || errorMessage(t, recorder) != "list origin tags: git ls-remote: unreachable" {
		t.Fatalf("origin failure = %d %s, want 500", recorder.Code, recorder.Body)
	}
}
