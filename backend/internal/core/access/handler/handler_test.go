package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/access"
)

const (
	testAdmin       = "admin@example.com"
	testMember      = "member@example.com"
	testProject     = "aaaa1111"
	permLifecycle   = access.Key("projects.lifecycle.manage")
	permAccessAdmin = access.Key("projects.access.manage")
)

// directory registers each email, mapped to whether it is an administrator.
type directory map[string]bool

// membership lists each project's members.
type membership map[string][]string

type permissionsRoutesFixture struct {
	handler     http.Handler
	permissions *access.Service
	roleID      string
	projectID   string
}

// IsAdmin reports whether email is a registered administrator.
func (d directory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d[access.NormalizeEmail(email)], nil
}

// IsRegistered reports whether email is registered.
func (d directory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d[access.NormalizeEmail(email)]
	return ok, nil
}

// HasAccess reports whether email is a member of projectID.
func (m membership) HasAccess(_ context.Context, projectID, email string) (bool, error) {
	for _, member := range m[projectID] {
		if member == access.NormalizeEmail(email) {
			return true, nil
		}
	}
	return false, nil
}

// adminContext is a context acting as the administrator.
func adminContext() context.Context {
	return access.ContextWithActor(context.Background(), access.UserActor(testAdmin))
}

// newPermissionsRoutesFixture serves the real permission service over its
// file store, with the two project permissions members hold by default, an
// administrator, a member of one project, and one role already defined.
func newPermissionsRoutesFixture(t *testing.T) permissionsRoutesFixture {
	t.Helper()
	registry, err := access.NewRegistry([]access.Definition{
		{Key: permLifecycle, Description: "Start and stop projects.", Scopes: []access.ScopeKind{access.ScopeProject},
			Baseline: access.BaselineProjectMember, Delegable: true},
		{Key: permAccessAdmin, Description: "Manage project members.", Scopes: []access.ScopeKind{access.ScopeProject},
			Baseline: access.BaselineProjectMember, Delegable: true},
	}, access.ManagementDefinitions())
	if err != nil {
		t.Fatal(err)
	}
	store, err := access.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := access.NewService(context.Background(), registry, store,
		directory{testAdmin: true, testMember: false}, membership{testProject: {testMember}})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(permissions).RegisterRoutes(mux)
	role, err := permissions.CreateRole(adminContext(), access.RoleInput{
		Name:  "Access managers",
		Rules: []access.RoleRule{{Permission: permAccessAdmin, Effect: access.Allow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return permissionsRoutesFixture{handler: mux, permissions: permissions, roleID: role.ID, projectID: testProject}
}

// do sends one request as email, or as nobody when email is "". The actor is
// attached as the auth middleware attaches it for a signed-in account.
func (f permissionsRoutesFixture) do(t *testing.T, email, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if email != "" {
		request = request.WithContext(access.ContextWithActor(request.Context(), access.UserActor(email)))
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

const (
	permissionsBase      = "/api/admin/permissions"
	assignmentJSON       = `{"userEmail":"member@example.com","permission":"projects.access.manage","effect":"allow","scope":{"kind":"project","id":"proj1"}}`
	assignmentDeletePath = permissionsBase + "/assignments?userEmail=member@example.com&permission=projects.access.manage&scopeKind=project&scopeId=proj1"
	roleJSON             = `{"name":"Lifecycle","description":"d","rules":[{"permission":"projects.lifecycle.manage","effect":"allow"}]}`
)

func (f permissionsRoutesFixture) bindingJSON() string {
	return `{"userEmail":"member@example.com","roleId":"` + f.roleID + `","scope":{"kind":"project","id":"proj1"}}`
}

func (f permissionsRoutesFixture) bindingDeletePath() string {
	return permissionsBase + "/bindings?userEmail=member@example.com&roleId=" + f.roleID + "&scopeKind=project&scopeId=proj1"
}

type permissionsRoute struct {
	name   string
	method string
	path   string
	body   string
	want   int
}

func (f permissionsRoutesFixture) routes() []permissionsRoute {
	return []permissionsRoute{
		{"list definitions", http.MethodGet, permissionsBase + "/definitions", "", http.StatusOK},
		{"list roles", http.MethodGet, permissionsBase + "/roles", "", http.StatusOK},
		{"list assignments", http.MethodGet, permissionsBase + "/assignments", "", http.StatusOK},
		{"list bindings", http.MethodGet, permissionsBase + "/bindings", "", http.StatusOK},
		{"set assignment", http.MethodPost, permissionsBase + "/assignments", assignmentJSON, http.StatusOK},
		{"remove assignment", http.MethodDelete, assignmentDeletePath, "", http.StatusNoContent},
		{"bind role", http.MethodPost, permissionsBase + "/bindings", f.bindingJSON(), http.StatusOK},
		{"unbind role", http.MethodDelete, f.bindingDeletePath(), "", http.StatusNoContent},
		{"create role", http.MethodPost, permissionsBase + "/roles", roleJSON, http.StatusOK},
		{"update role", http.MethodPut, permissionsBase + "/roles/" + f.roleID, strings.Replace(roleJSON, "Lifecycle", "Renamed", 1), http.StatusOK},
		{"delete role", http.MethodDelete, permissionsBase + "/roles/" + f.roleID, "", http.StatusNoContent},
	}
}

func TestPermissionsRoutesAllowAdministrator(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	for _, route := range fixture.routes() {
		response := fixture.do(t, "admin@example.com", route.method, route.path, route.body)
		if response.Code != route.want {
			t.Fatalf("%s: status = %d, want %d: %s", route.name, response.Code, route.want, response.Body)
		}
	}
}

func TestPermissionsRoutesDenyOrdinaryMembersWith403(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	for _, route := range fixture.routes() {
		response := fixture.do(t, "member@example.com", route.method, route.path, route.body)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s: status = %d, want 403: %s", route.name, response.Code, response.Body)
		}
	}
}

func TestPermissionsRoutesRejectAnonymousCallers(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	response := fixture.do(t, "", http.MethodGet, permissionsBase+"/roles", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", response.Code)
	}
}

func TestPermissionsRoutesRejectMalformedInputWith400(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	for _, route := range []permissionsRoute{
		{"assignment json", http.MethodPost, permissionsBase + "/assignments", "{", 0},
		{"assignment unknown permission", http.MethodPost, permissionsBase + "/assignments",
			`{"userEmail":"member@example.com","permission":"nope.nope.nope","effect":"allow","scope":{"kind":"platform"}}`, 0},
		{"assignment bad effect", http.MethodPost, permissionsBase + "/assignments",
			strings.Replace(assignmentJSON, `"allow"`, `"maybe"`, 1), 0},
		{"assignment bad scope", http.MethodPost, permissionsBase + "/assignments",
			strings.Replace(assignmentJSON, `"project"`, `"galaxy"`, 1), 0},
		{"assignment unregistered user", http.MethodPost, permissionsBase + "/assignments",
			strings.Replace(assignmentJSON, "member@example.com", "ghost@example.com", 1), 0},
		{"assignment delete without keys", http.MethodDelete, permissionsBase + "/assignments", "", 0},
		{"binding json", http.MethodPost, permissionsBase + "/bindings", "{", 0},
		{"binding scope unsupported by role", http.MethodPost, permissionsBase + "/bindings",
			`{"userEmail":"member@example.com","roleId":"` + fixture.roleID + `","scope":{"kind":"platform"}}`, 0},
		{"binding delete without keys", http.MethodDelete, permissionsBase + "/bindings", "", 0},
		{"role json", http.MethodPost, permissionsBase + "/roles", "{", 0},
		{"role without rules", http.MethodPost, permissionsBase + "/roles", `{"name":"Empty","rules":[]}`, 0},
		{"role update json", http.MethodPut, permissionsBase + "/roles/" + fixture.roleID, "{", 0},
	} {
		response := fixture.do(t, "admin@example.com", route.method, route.path, route.body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400: %s", route.name, response.Code, response.Body)
		}
	}
}

func TestPermissionsRepeatedWritesReturn200(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	for _, route := range []permissionsRoute{
		{"assignment", http.MethodPost, permissionsBase + "/assignments", assignmentJSON, 0},
		{"binding", http.MethodPost, permissionsBase + "/bindings", fixture.bindingJSON(), 0},
	} {
		var ids []string
		for attempt := 0; attempt < 2; attempt++ {
			response := fixture.do(t, "admin@example.com", route.method, route.path, route.body)
			if response.Code != http.StatusOK {
				t.Fatalf("%s attempt %d: status = %d, want 200: %s", route.name, attempt, response.Code, response.Body)
			}
			var record struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &record); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, record.ID)
		}
		if ids[0] == "" || ids[0] != ids[1] {
			t.Fatalf("%s: repeated write ids = %v, want the same record", route.name, ids)
		}
	}
}

func TestPermissionsDifferentEffectUpdatesTheAssignment(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	fixture.do(t, "admin@example.com", http.MethodPost, permissionsBase+"/assignments", assignmentJSON)
	denied := strings.Replace(assignmentJSON, `"allow"`, `"deny"`, 1)
	response := fixture.do(t, "admin@example.com", http.MethodPost, permissionsBase+"/assignments", denied)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"effect":"deny"`) {
		t.Fatalf("status = %d body = %s, want 200 with the deny effect", response.Code, response.Body)
	}
	list := fixture.do(t, "admin@example.com", http.MethodGet, permissionsBase+"/assignments", "")
	if strings.Count(list.Body.String(), `"userEmail"`) != 1 {
		t.Fatalf("assignments = %s, want one record", list.Body)
	}
}

func TestPermissionsDeleteBoundRoleNeedsUnbind(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	fixture.do(t, "admin@example.com", http.MethodPost, permissionsBase+"/bindings", fixture.bindingJSON())
	path := permissionsBase + "/roles/" + fixture.roleID
	if got := fixture.do(t, "admin@example.com", http.MethodDelete, path, "").Code; got != http.StatusConflict {
		t.Fatalf("delete bound role status = %d, want 409", got)
	}
	if got := fixture.do(t, "admin@example.com", http.MethodDelete, path+"?unbind=true", "").Code; got != http.StatusNoContent {
		t.Fatalf("delete with unbind status = %d, want 204", got)
	}
}

func TestPermissionsListsUseEmptyArraysAndTaggedFields(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	assignments := fixture.do(t, "admin@example.com", http.MethodGet, permissionsBase+"/assignments", "")
	if strings.TrimSpace(assignments.Body.String()) != `{"assignments":[]}` {
		t.Fatalf("assignments = %s, want an empty array", assignments.Body)
	}
	definitions := fixture.do(t, "admin@example.com", http.MethodGet, permissionsBase+"/definitions", "")
	for _, field := range []string{`"key"`, `"description"`, `"scopes"`, `"baseline"`, `"delegable"`} {
		if !strings.Contains(definitions.Body.String(), field) {
			t.Fatalf("definitions = %s, missing %s", definitions.Body, field)
		}
	}
	roles := fixture.do(t, "admin@example.com", http.MethodGet, permissionsBase+"/roles", "")
	for _, field := range []string{`"id"`, `"name"`, `"rules"`, `"createdBy"`, `"createdAt"`, `"updatedAt"`} {
		if !strings.Contains(roles.Body.String(), field) {
			t.Fatalf("roles = %s, missing %s", roles.Body, field)
		}
	}
}

func TestPermissionsDefinitionsAreReadOnly(t *testing.T) {
	fixture := newPermissionsRoutesFixture(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		response := fixture.do(t, "admin@example.com", method, permissionsBase+"/definitions", "{}")
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s definitions status = %d, want 405", method, response.Code)
		}
	}
}

func TestEffectivePermissionsHTTPUsesEncodedDecisionsAndScope(t *testing.T) {
	f := newPermissionsRoutesFixture(t)
	for _, email := range []string{"member@example.com", "admin@example.com"} {
		response := f.do(t, email, "GET", permissionsBase+"/effective?projectId="+f.projectID, "")
		if response.Code != 200 {
			t.Fatalf("%s: %d %s", email, response.Code, response.Body)
		}
		var decisions map[string]bool
		if err := json.Unmarshal(response.Body.Bytes(), &decisions); err != nil {
			t.Fatal(err)
		}
		if !decisions["projects.lifecycle.manage"] {
			t.Fatalf("missing project baseline: %v", decisions)
		}
		if _, ok := decisions["permissions.roles.manage"]; ok {
			t.Fatal("platform decision leaked into project scope")
		}
	}
	response := f.do(t, "member@example.com", "GET", permissionsBase+"/effective?projectId=other", "")
	var decisions map[string]bool
	if err := json.Unmarshal(response.Body.Bytes(), &decisions); err != nil {
		t.Fatal(err)
	}
	if decisions["projects.lifecycle.manage"] {
		t.Fatal("scope isolation lost")
	}
	response = f.do(t, "", "GET", permissionsBase+"/effective", "")
	if response.Code != 401 {
		t.Fatalf("anonymous: %d", response.Code)
	}
}

func TestPermissionsUnexpectedErrorsDoNotExposeInternals(t *testing.T) {
	response := httptest.NewRecorder()
	SendError(response, errors.New("rename /opt/remote.futrx/data/permissions.json.tmp: no space left on device"))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", response.Code)
	}
	if body := response.Body.String(); strings.Contains(body, "permissions.json") || !strings.Contains(body, "internal server error") {
		t.Fatalf("body = %s", body)
	}
}

// A stale application permission must neither break the admin and effective
// endpoints nor become impossible to clean up.
func TestPermissionsRoutesSurviveInertApplicationRules(t *testing.T) {
	f := newPermissionsRoutesFixture(t)
	const appKey = access.Key("app.notes.project-use")
	app := []access.Definition{{
		Key: appKey, Description: "Use Notes.", Scopes: []access.ScopeKind{access.ScopeProject},
	}}
	if err := f.permissions.ReplaceApplicationDefinitions(app); err != nil {
		t.Fatal(err)
	}
	if _, err := f.permissions.SetAssignment(adminContext(), access.AssignmentInput{
		UserEmail: testMember, Permission: appKey, Effect: access.Allow, Scope: access.ProjectScope("proj1"),
	}); err != nil {
		t.Fatal(err)
	}
	effective := f.do(t, testAdmin, "GET", permissionsBase+"/effective?projectId=proj1", "")
	if effective.Code != http.StatusOK || !strings.Contains(effective.Body.String(), string(appKey)) {
		t.Fatalf("effective with overlay = %d %s, want 200 listing %s", effective.Code, effective.Body, appKey)
	}

	if err := f.permissions.ReplaceApplicationDefinitions(nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/definitions", "/roles", "/assignments", "/bindings", "/effective?projectId=proj1"} {
		if response := f.do(t, testAdmin, "GET", permissionsBase+path, ""); response.Code != http.StatusOK {
			t.Errorf("GET %s with inert rules = %d %s, want 200", path, response.Code, response.Body)
		}
	}
	del := permissionsBase + "/assignments?userEmail=member@example.com&permission=app.notes.project-use&scopeKind=project&scopeId=proj1"
	if response := f.do(t, testAdmin, "DELETE", del, ""); response.Code != http.StatusNoContent {
		t.Fatalf("DELETE inert assignment = %d %s, want 204", response.Code, response.Body)
	}
	body := `{"userEmail":"member@example.com","permission":"app.notes.project-use","effect":"allow","scope":{"kind":"project","id":"proj1"}}`
	if response := f.do(t, testAdmin, "POST", permissionsBase+"/assignments", body); response.Code != http.StatusBadRequest {
		t.Fatalf("POST new inert assignment = %d, want 400 (not 500)", response.Code)
	}
}
