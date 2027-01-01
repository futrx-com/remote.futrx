package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
)

func TestReviewOnlyListsOlderVariablesForTheirManagers(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	started := f.now.Unix()
	f.directory.projects = append(f.directory.projects, project.Meta{ID: otherProject, Name: "Another", Status: project.StatusStopped})
	f.directory.variableTimes[otherProject] = started - 1
	f.directory.variableTimes[projectID] = started
	f.directory.plain["HCLOUD_TOKEN"] = true
	if err := f.UpdateContainers(ctx); err != nil {
		t.Fatal(err)
	}
	check := func(email string, want ...project.ID) {
		t.Helper()
		got, err := f.Notice(ctx, email)
		if err != nil || len(got) != len(want) {
			t.Fatalf("notice for %s = %v, %v", email, got, err)
		}
		for i, id := range want {
			if got[i].ProjectID != id {
				t.Fatalf("unexpected project %s", got[i].ProjectID)
			}
		}
	}
	check(member)
	check("admin@example.com", otherProject)
	f.directory.variableTimes[projectID] = 0 // Older records may have no date.
	check(member, projectID)
	check("admin@example.com", otherProject, projectID)
	check("outsider@example.com")
	check("unknown@example.com")
	f.permissions.denied = true
	check(member)
	f.permissions.denied = false
	if err := f.Dismiss(strings.ToUpper(member)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(24 * time.Hour)
	f.Service = f.open(t)
	if err := f.UpdateContainers(ctx); err != nil {
		t.Fatal(err)
	}
	check(member)
	check("admin@example.com", otherProject, projectID)
	f.directory.variableTimes[otherProject] = started + 1
	delete(f.directory.variableTimes, projectID)
	check("admin@example.com")
	if _, err := os.Stat(f.keyPath); !os.IsNotExist(err) || len(f.directory.refreshed) != 0 {
		t.Fatal("review created an encryption key or changed a container")
	}
}

func TestNoticeRoute(t *testing.T) {
	f := newFixture(t)
	f.directory.variableTimes[projectID] = f.now.Unix() - 1
	if err := f.UpdateContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	transport.New(f.Service).RegisterRoutes(mux)
	call := func(method, email string) (int, string) {
		request := httptest.NewRequest(method, vault.NoticeRoute, nil)
		if email != "" {
			request = request.WithContext(coretransport.WithCaller(request.Context(), coreaccess.Caller{Email: email}))
		}
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response.Code, strings.TrimSpace(response.Body.String())
	}
	const listed = `{"projects":[{"projectId":"aaaaaaaaaaa1","name":"Project 1"}]}`
	for _, step := range []struct {
		method, email string
		status        int
		body          string
	}{
		{http.MethodGet, "", http.StatusUnauthorized, ""},
		{http.MethodDelete, "", http.StatusUnauthorized, ""},
		{http.MethodPost, member, http.StatusMethodNotAllowed, ""},
		{http.MethodGet, member, http.StatusOK, listed},
		{http.MethodDelete, member, http.StatusOK, `{"ok":true}`},
		{http.MethodGet, member, http.StatusOK, `{"projects":[]}`},
		{http.MethodGet, "admin@example.com", http.StatusOK, listed},
	} {
		if status, body := call(step.method, step.email); status != step.status || step.body != "" && body != step.body {
			t.Errorf("%s as %q = %d %s", step.method, step.email, status, body)
		}
	}
}
