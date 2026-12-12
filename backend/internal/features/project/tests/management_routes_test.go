package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
)

func projectAPI(t *testing.T, data, workspaces string, containers service.ContainerDependencies, config transport.Config) *http.ServeMux {
	t.Helper()
	repo, err := storage.NewWithWorkspaceRoot(data, workspaces)
	if err != nil {
		t.Fatal(err)
	}
	access, err := storage.NewAccessStore(data)
	if err != nil {
		t.Fatal(err)
	}
	secrets, err := storage.NewSecretStore(data)
	if err != nil {
		t.Fatal(err)
	}
	projects := service.New(repo, containers, secrets, access, service.WithAuthorizer(allowAllAuthorizer{}))
	mux := http.NewServeMux()
	transport.New(projects, config).RegisterRoutes(mux)
	return mux
}

func projectRequest(t *testing.T, api http.Handler, caller coreaccess.Caller, method, path, body string, status int, result any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if caller.Email != "" {
		req = req.WithContext(coretransport.WithCaller(req.Context(), caller))
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	if result != nil {
		if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
			t.Fatalf("%s %s response: %v", method, path, err)
		}
	}
}

func createProject(t *testing.T, api http.Handler, caller coreaccess.Caller, name string) project.Meta {
	t.Helper()
	body, err := json.Marshal(service.CreateInput{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	var m project.Meta
	projectRequest(t, api, caller, "POST", project.CollectionRoute, string(body), 201, &m)
	if !project.ValidID(m.ID) || m.Name != name || m.Slug == "" {
		t.Fatalf("created project = %+v", m)
	}
	return m
}

func TestProjectManagementPersistsAcrossReopen(t *testing.T) {
	data, workspaces := t.TempDir(), t.TempDir()
	admin := coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	member := coreaccess.Caller{Email: "member@example.com"}
	config := transport.Config{Members: registeredMembers{member.Email: true}}
	open := func() *http.ServeMux { return projectAPI(t, data, workspaces, service.ContainerDependencies{}, config) }
	api := open()
	first := createProject(t, api, member, "Member project")
	second := createProject(t, api, admin, "Admin project")
	path := project.ResourceRoute + string(first.ID)
	secondPath := project.ResourceRoute + string(second.ID)
	var visible []project.Meta
	projectRequest(t, api, member, "GET", project.CollectionRoute, "", 200, &visible)
	if len(visible) != 1 || visible[0].ID != first.ID {
		t.Fatalf("member's visible projects = %+v", visible)
	}
	order := fmt.Sprintf(`{"ids":[%q,%q,%q]}`, first.ID, second.ID, first.ID)
	projectRequest(t, api, member, "POST", project.ReorderRoute, order, 403, nil)
	var unchanged project.Meta
	projectRequest(t, api, member, "GET", path, "", 200, &unchanged)
	if unchanged != first {
		t.Fatalf("unauthorized reorder altered first project: %+v", unchanged)
	}
	projectRequest(t, api, admin, "POST", project.ReorderRoute, order, 200, &visible)
	if len(visible) != 2 || visible[0].ID != first.ID || visible[1].ID != second.ID || visible[0].Order <= visible[1].Order {
		t.Fatalf("reorder result = %+v", visible)
	}
	projectRequest(t, api, member, "PATCH", path, `{"name":"Renamed project"}`, 200, nil)
	projectRequest(t, api, admin, "POST", secondPath+"/access", `{"email":" MEMBER@example.com "}`, 200, nil)

	api = open()
	projectRequest(t, api, member, "GET", project.CollectionRoute, "", 200, &visible)
	if len(visible) != 2 || visible[0].ID != first.ID || visible[0].Name != "Renamed project" || visible[0].Slug != first.Slug || visible[1].ID != second.ID {
		t.Fatalf("reopened projects = %+v", visible)
	}
	var members []string
	projectRequest(t, api, member, "GET", secondPath+"/access", "", 200, &members)
	if !slices.Equal(members, []string{admin.Email, member.Email}) {
		t.Fatalf("reopened access = %v", members)
	}
	projectRequest(t, api, member, "DELETE", secondPath+"/access/"+member.Email, "", 200, nil)
	projectRequest(t, api, member, "GET", secondPath, "", 403, nil)
	projectRequest(t, api, member, "DELETE", path, "", 403, nil)
	projectRequest(t, api, admin, "DELETE", path, "", 200, nil)
	projectRequest(t, open(), admin, "GET", path, "", 404, nil)
}

type projectEnvironment struct {
	name  string
	set   map[string]string
	unset []string
}

func (env *projectEnvironment) ApplyDiff(_ context.Context, name string, set map[string]string, unset []string) error {
	env.name, env.set, env.unset = name, set, unset
	return nil
}

func TestProjectSecretsPersistAndPropagate(t *testing.T) {
	data, workspaces := t.TempDir(), t.TempDir()
	member := coreaccess.Caller{Email: "member@example.com"}
	env := &projectEnvironment{}
	open := func() *http.ServeMux {
		return projectAPI(t, data, workspaces, service.ContainerDependencies{Environment: env}, transport.Config{})
	}
	api := open()
	m := createProject(t, api, member, "Secret store")
	if err := os.MkdirAll(m.Cwd, 0750); err != nil {
		t.Fatal(err)
	}
	path := project.ResourceRoute + string(m.ID) + "/secrets"
	projectRequest(t, api, member, "PUT", path+"/bad-key", `{"value":"unused"}`, 400, nil)
	const value = "example \"one\"\\two\n\r"
	var saved project.Secret
	projectRequest(t, api, member, "PUT", path+"/SETTING", `{"value":"example \"one\"\\two\n\r"}`, 200, &saved)
	if saved.Key != "SETTING" || saved.Value != value || env.name != m.ContainerName || env.set["SETTING"] != value || len(env.unset) != 0 {
		t.Fatalf("secret write returned %+v, propagated %+v", saved, env)
	}
	api = open()
	var entries []project.Secret
	projectRequest(t, api, member, "GET", path, "", 200, &entries)
	if len(entries) != 1 || entries[0] != saved {
		t.Fatalf("reopened secrets = %+v", entries)
	}
	projectRequest(t, api, member, "DELETE", path+"/SETTING", "", 200, nil)
	if env.name != m.ContainerName || len(env.set) != 0 || !slices.Equal(env.unset, []string{"SETTING"}) {
		t.Fatalf("secret removal propagated %+v", env)
	}
	projectRequest(t, open(), member, "GET", path, "", 200, &entries)
	if entries == nil || len(entries) != 0 {
		t.Fatalf("secrets after removal = %#v", entries)
	}
}

func TestContainerManagementRoutes(t *testing.T) {
	admin := coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	member := coreaccess.Caller{Email: "member@example.com"}
	lifecycle := &startTestLifecycle{}
	api := projectAPI(t, t.TempDir(), t.TempDir(), service.ContainerDependencies{Lifecycle: lifecycle}, transport.Config{})
	m := createProject(t, api, member, "Managed container")
	path := project.ResourceRoute + string(m.ID)
	for _, action := range []struct {
		path string
		want project.Status
	}{
		{"stop", project.StatusStopped}, {"start", project.StatusRunning}, {"restart", project.StatusRunning},
	} {
		var got project.Meta
		projectRequest(t, api, member, "POST", path+"/"+action.path, "", 200, &got)
		if got.ID != m.ID || got.Status != action.want || string(lifecycle.state) != strings.ToUpper(string(action.want)) {
			t.Fatalf("%s returned %+v, runtime %q", action.path, got, lifecycle.state)
		}
	}
	projectRequest(t, api, member, "PUT", path+"/limits", `{"cpu":"2"}`, 403, nil)
	projectRequest(t, api, admin, "PUT", path+"/limits", `{"cpu":"0"}`, 400, nil)
	var snapshot service.ContainerInspect
	projectRequest(t, api, admin, "PUT", path+"/limits", `{"cpu":" 2 ","memory":"4GiB"}`, 200, &snapshot)
	limits := project.ContainerLimits{CPU: "2", Memory: "4GiB"}
	if snapshot.LimitOverrides == nil || *snapshot.LimitOverrides != limits {
		t.Fatalf("set limits returned %+v", snapshot)
	}
	for _, req := range []struct{ method, action string }{{"GET", "container"}, {"POST", "repair-network"}} {
		var got service.ContainerInspect
		projectRequest(t, api, member, req.method, path+"/"+req.action, "", 200, &got)
		if got.Name != m.ContainerName || got.LimitOverrides == nil || *got.LimitOverrides != limits {
			t.Fatalf("%s returned %+v", req.action, got)
		}
	}
	projectRequest(t, api, admin, "PUT", path+"/limits", "{}", 200, nil)
	var got project.Meta
	projectRequest(t, api, member, "GET", path, "", 200, &got)
	if got.ResourceLimits != nil {
		t.Fatalf("cleared overrides = %+v", got.ResourceLimits)
	}
	var apps []service.ContainerApp
	projectRequest(t, api, member, "GET", path+"/apps", "", 200, &apps)
	if apps == nil || len(apps) != 0 {
		t.Fatalf("apps without listeners = %#v", apps)
	}
}

func TestProjectRoutesRejectInvalidRequests(t *testing.T) {
	admin := coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	api := projectAPI(t, t.TempDir(), t.TempDir(), service.ContainerDependencies{}, transport.Config{})
	m := createProject(t, api, admin, "Route validation")
	path := project.ResourceRoute + string(m.ID)
	for _, tc := range []struct {
		method, path, body string
		want               int
		message            string
	}{
		{"DELETE", project.CollectionRoute, "", 405, "method not allowed"},
		{"POST", project.CollectionRoute, "{", 400, "invalid json"},
		{"POST", project.CollectionRoute, `{"name":"Route validation"}`, 409, "project name already exists"},
		{"GET", project.ReorderRoute, "", 405, "method not allowed"},
		{"POST", project.ReorderRoute, "{", 400, "invalid json"},
		{"POST", project.ReorderRoute, `{"ids":["wrong"]}`, 400, "invalid project id"},
		{"GET", project.ResourceRoute, "", 400, "missing id"},
		{"GET", path + "/unknown", "", 404, "unknown action"},
		{"POST", path, "", 405, "method not allowed"},
		{"PATCH", path, "{", 400, "invalid json"},
		{"PATCH", path, `{"name":"a--b"}`, 400, project.ErrReservedNameSeparator.Error()},
		{"GET", path + "/start", "", 405, "method not allowed"},
		{"GET", path + "/stop", "", 405, "method not allowed"},
		{"GET", path + "/restart", "", 405, "method not allowed"},
		{"GET", path + "/repair-network", "", 405, "method not allowed"},
		{"POST", path + "/container", "", 405, "method not allowed"},
		{"POST", path + "/apps", "", 405, "method not allowed"},
		{"GET", path + "/limits", "", 405, "method not allowed"},
		{"PUT", path + "/limits", "{", 400, "invalid json"},
		{"PUT", path + "/secrets", "", 405, "method not allowed"},
		{"PUT", path + "/secrets/", "", 400, "missing secret key"},
		{"PUT", path + "/secrets/SETTING", "{", 400, "invalid json"},
		{"GET", path + "/secrets/SETTING", "", 405, "method not allowed"},
		{"DELETE", path + "/secrets/1bad", "", 400, project.ErrInvalidSecretKey.Error()},
		{"POST", path + "/access", "{", 400, "invalid json"},
		{"POST", path + "/access", `{"email":" "}`, 400, "missing email"},
		{"PUT", path + "/access", "", 405, "method not allowed"},
		{"DELETE", path + "/access/", "", 400, "missing email"},
		{"GET", path + "/access/member@example.com", "", 405, "method not allowed"},
	} {
		t.Run(tc.method+" "+tc.path+" "+tc.message, func(t *testing.T) {
			var response struct{ Error string }
			projectRequest(t, api, admin, tc.method, tc.path, tc.body, tc.want, &response)
			if response.Error != tc.message {
				t.Fatalf("error = %q, want %q", response.Error, tc.message)
			}
		})
	}
}

func TestProjectApplicationCertificateAdmission(t *testing.T) {
	admin := coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	var expectedID project.ID
	config := transport.Config{
		PublicHostname: "remote.example.test",
		ApplicationSubdomain: func(_ context.Context, id, label string) (string, bool, error) {
			if id != string(expectedID) {
				t.Fatalf("application lookup for %q, want %q", id, expectedID)
			}
			switch label {
			case "editor":
				return "editor", true, nil
			case "alias":
				return "editor", true, nil
			default:
				return "", false, nil
			}
		},
	}
	api := projectAPI(t, t.TempDir(), t.TempDir(), service.ContainerDependencies{}, config)
	m := createProject(t, api, admin, "App host")
	expectedID = m.ID
	domain := "--" + m.Slug + ".remote.example.test"
	for _, tc := range []struct {
		host   string
		status int
	}{
		{"editor" + domain, 200}, {"alias" + domain, 404}, {"stopped" + domain, 404},
		{"editor--unknown.remote.example.test", 404}, {"malformed.remote.example.test", 404}, {"", 400},
	} {
		projectRequest(t, api, coreaccess.Caller{}, "GET", project.TLSAskRoute+"?domain="+tc.host, "", tc.status, nil)
	}
	projectRequest(t, api, coreaccess.Caller{}, "POST", project.TLSAskRoute, "", 405, nil)
}

func TestMissingProjectRoutesReturnNotFound(t *testing.T) {
	api := projectAPI(t, t.TempDir(), t.TempDir(), service.ContainerDependencies{}, transport.Config{})
	admin := coreaccess.Caller{Email: "admin@example.com", IsAdmin: true}
	for _, tc := range []struct{ method, suffix, body string }{
		{"GET", "", ""}, {"PATCH", "", `{"name":"new"}`}, {"DELETE", "", ""},
		{"POST", "/stop", ""}, {"POST", "/start", ""}, {"POST", "/restart", ""},
		{"POST", "/repair-network", ""}, {"GET", "/container", ""}, {"GET", "/apps", ""},
		{"PUT", "/limits", "{}"}, {"GET", "/secrets", ""},
		{"PUT", "/secrets/SETTING", `{"value":"sample"}`}, {"DELETE", "/secrets/SETTING", ""},
		{"GET", "/access", ""}, {"POST", "/access", `{"email":"new@example.com"}`},
		{"DELETE", "/access/member@example.com", ""},
	} {
		t.Run(tc.method+" "+tc.suffix, func(t *testing.T) {
			var response struct{ Error string }
			projectRequest(t, api, admin, tc.method, project.ResourceRoute+"abcd"+tc.suffix, tc.body, 404, &response)
			if response.Error != "project not found" {
				t.Fatalf("error = %q", response.Error)
			}
		})
	}
}
