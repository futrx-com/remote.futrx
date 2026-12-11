package tests

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
)

type usageRoute struct{}

func (usageRoute) HandleProjectSummary(w http.ResponseWriter, _ *http.Request, id string) {
	fmt.Fprint(w, id)
}

type applicationRoute struct{}

func (applicationRoute) HandleProject(w http.ResponseWriter, _ *http.Request, id string, parts []string) {
	fmt.Fprint(w, id, " ", strings.Join(parts, "|"))
}

type shareRoute struct{}

func (shareRoute) HandleProject(w http.ResponseWriter, _ *http.Request, id service.ID, email string, parts []string) error {
	if len(parts) == 0 {
		return project.ErrNotFound
	}
	fmt.Fprint(w, id, " ", email, " ", strings.Join(parts, "|"))
	return nil
}

// The project router hands its usage, applications, and shares child routes
// to the routes it is given, after checking project access, and answers 503
// for any it was not given.
func TestProjectSubroutes(t *testing.T) {
	stores, err := storage.OpenRepositories(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := service.New(stores.Projects, service.ContainerDependencies{}, stores.Secrets, stores.Access)
	member := coreaccess.Caller{Email: "member@example.com"}
	outsider := coreaccess.Caller{Email: "other@example.com"}
	m, err := svc.Create(coreaccess.ContextWithSystemActor(context.Background()), service.CreateInput{Name: "Project routes"}, member.Email)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	transport.New(svc, transport.Config{Usage: usageRoute{}, Applications: applicationRoute{}, Shares: shareRoute{}}).RegisterRoutes(mux)
	empty := http.NewServeMux()
	transport.New(svc, transport.Config{}).RegisterRoutes(empty)
	for _, tc := range []struct {
		api    *http.ServeMux
		caller coreaccess.Caller
		path   string
		status int
		text   string
	}{
		{mux, member, "usage", 200, string(m.ID)},
		{mux, member, "applications/install/detail", 200, fmt.Sprintf("%s %s|applications|install/detail", m.ID, m.ID)},
		{mux, member, "shares/item", 200, fmt.Sprintf("%s %s item", m.ID, member.Email)},
		{mux, member, "shares", 404, "project not found"},
		{mux, outsider, "applications/install/detail", 403, project.ErrNotMember.Error()},
		{empty, member, "usage", 503, "usage ledger unavailable"},
		{empty, member, "applications", 503, "applications unavailable"},
		{empty, member, "shares", 503, "share link store is not configured"},
	} {
		req := httptest.NewRequest("GET", project.ResourceRoute+string(m.ID)+"/"+tc.path, nil)
		req = req.WithContext(coretransport.WithCaller(req.Context(), tc.caller))
		w := httptest.NewRecorder()
		tc.api.ServeHTTP(w, req)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.text) {
			t.Errorf("%s as %s returned %d %q, want %d containing %q", tc.path, tc.caller.Email, w.Code, w.Body, tc.status, tc.text)
		}
	}
}

// Opening the project stores reports which one failed and returns none.
func TestProjectRepositoryInitializationFailure(t *testing.T) {
	for _, dir := range []string{"projects", "projectsecrets", "projectaccess"} {
		t.Run(dir, func(t *testing.T) {
			data := t.TempDir()
			if err := os.WriteFile(filepath.Join(data, dir), []byte("occupied"), 0600); err != nil {
				t.Fatal(err)
			}
			stores, err := storage.OpenRepositories(data, t.TempDir())
			if err == nil || !strings.Contains(err.Error(), dir) || stores != (storage.Repositories{}) {
				t.Fatalf("opening with blocked %s returned %+v, %v", dir, stores, err)
			}
		})
	}
}
