package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
)

// membershipDirectory registers each email, mapped to whether it is an
// administrator.
type membershipDirectory map[string]bool

// membershipAccess answers the permission service's membership question from
// the project access store, as the wiring does.
type membershipAccess struct {
	access service.AccessRepository
}

// policyStore is an in-memory permission policy.
type policyStore struct {
	mu    sync.Mutex
	state coreaccess.State
}

// membershipRoutesFixture serves the project routes over file stores, with
// the real permission service deciding over an empty policy, and one project
// whose only member is member@example.com.
type membershipRoutesFixture struct {
	handler     http.Handler
	users       membershipDirectory
	projects    *service.Service
	permissions *coreaccess.Service
	policy      *policyStore
	projectID   string
}

// newMembershipRoutesFixture builds the fixture. An administrator, a member,
// and a registered outsider are known.
func newMembershipRoutesFixture(t *testing.T) membershipRoutesFixture {
	t.Helper()
	dataDir := t.TempDir()
	repo, err := storage.NewWithWorkspaceRoot(dataDir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	access := newAccessStore(t, dataDir)
	users := membershipDirectory{
		"admin@example.com":    true,
		"member@example.com":   false,
		"outsider@example.com": false,
	}
	policy := &policyStore{}
	permissions := newPermissions(t, users, policy, access)
	projects := service.New(repo, service.ContainerDependencies{}, nil, access, service.WithAuthorizer(permissions))
	created, err := projects.Create(adminContext(), service.CreateInput{Name: "Members Only"}, "member@example.com")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	transport.New(projects, transport.Config{
		PublicHostname: "remote.example.test",
		Subroutes: map[string]transport.Subroute{
			// No share store is configured, so share management answers
			// unavailable once the project router lets the caller through.
			projectshare.RouteSegment: func(w http.ResponseWriter, _ *http.Request, _ service.ID, _ string, _ []string) error {
				coretransport.SendErr(w, http.StatusServiceUnavailable, projectshare.ErrUnavailable.Error())
				return nil
			},
		},
	}).RegisterRoutes(mux)
	return membershipRoutesFixture{
		handler:     mux,
		users:       users,
		projects:    projects,
		permissions: permissions,
		policy:      policy,
		projectID:   string(created.ID),
	}
}

// newPermissions returns a permission service over policy with the
// management and project permissions registered.
func newPermissions(t *testing.T, users membershipDirectory, policy *policyStore, access service.AccessRepository) *coreaccess.Service {
	t.Helper()
	registry, err := coreaccess.NewRegistry(coreaccess.ManagementDefinitions(), service.PermissionDefinitions())
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(context.Background(), registry, policy, users, membershipAccess{access: access})
	if err != nil {
		t.Fatal(err)
	}
	return permissions
}

// do sends one request as email, or as nobody when email is "". The caller
// and actor are attached as the auth middleware attaches them for a valid
// session of a registered account.
func (f membershipRoutesFixture) do(t *testing.T, email, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if email != "" {
		ctx := coretransport.WithCaller(request.Context(), coreaccess.Caller{Email: email, IsAdmin: f.users[email]})
		request = request.WithContext(coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email)))
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

// adminContext is a context acting as the administrator.
func adminContext() context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("admin@example.com"))
}

// IsAdmin reports whether email is a registered administrator.
func (d membershipDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d[coreaccess.NormalizeEmail(email)], nil
}

// IsRegistered reports whether email is registered.
func (d membershipDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d[coreaccess.NormalizeEmail(email)]
	return ok, nil
}

// HasAccess reports whether email is a member of projectID.
func (m membershipAccess) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.access.Has(ctx, service.ID(projectID), coreaccess.NormalizeEmail(email))
}

// Load returns the policy.
func (p *policyStore) Load(context.Context) (coreaccess.State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state, nil
}

// Mutate applies change to the policy.
func (p *policyStore) Mutate(_ context.Context, change func(coreaccess.State) (coreaccess.State, []coreaccess.AuditEvent, error)) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	next, _, err := change(p.state)
	if err != nil {
		return err
	}
	p.state = next
	return nil
}

// These routes were protected only by the handler's admin-or-member check
// before authorization moved into the project service. With an empty
// permission store the visible behavior must be exactly that.
func TestProjectLifecycleAndAccessRoutesRequireMembershipOrAdministrator(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	base := "/api/projects/" + fixture.projectID

	routes := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"start", http.MethodPost, base + "/start", ""},
		{"stop", http.MethodPost, base + "/stop", ""},
		{"restart", http.MethodPost, base + "/restart", ""},
		{"repair network", http.MethodPost, base + "/repair-network", ""},
		{"list access", http.MethodGet, base + "/access", ""},
	}
	callers := []struct {
		name       string
		email      string
		wantStatus int
	}{
		{"member", "member@example.com", http.StatusOK},
		{"administrator", "admin@example.com", http.StatusOK},
		{"registered non-member", "outsider@example.com", http.StatusForbidden},
	}
	for _, route := range routes {
		for _, caller := range callers {
			t.Run(route.name+"/"+caller.name, func(t *testing.T) {
				response := fixture.do(t, caller.email, route.method, route.path, route.body)
				if response.Code != caller.wantStatus {
					t.Fatalf("status = %d, want %d, body = %s", response.Code, caller.wantStatus, response.Body.String())
				}
			})
		}
	}
}

func TestProjectAccessMutationRoutesRequireMembershipOrAdministrator(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	base := "/api/projects/" + fixture.projectID + "/access"

	forbidden := fixture.do(t, "outsider@example.com", http.MethodPost, base, `{"email":"outsider@example.com"}`)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("non-member add status = %d, want %d", forbidden.Code, http.StatusForbidden)
	}

	added := fixture.do(t, "member@example.com", http.MethodPost, base, `{"email":"outsider@example.com"}`)
	if added.Code != http.StatusOK {
		t.Fatalf("member add status = %d, body = %s", added.Code, added.Body.String())
	}
	removed := fixture.do(t, "admin@example.com", http.MethodDelete, base+"/outsider@example.com", "")
	if removed.Code != http.StatusOK {
		t.Fatalf("administrator remove status = %d, body = %s", removed.Code, removed.Body.String())
	}
}

func TestProjectRoutesRejectAnonymousCallers(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)

	response := fixture.do(t, "", http.MethodPost, "/api/projects/"+fixture.projectID+"/start", "")
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

// A project-scoped deny stops the operation even though the handler's
// membership check passes; the denial comes from the service.
func TestProjectScopedDenyBlocksRoutesThatPassTheMembershipCheck(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	base := "/api/projects/" + fixture.projectID
	for _, key := range []coreaccess.Key{
		project.PermissionLifecycleManage, project.PermissionAccessManage,
	} {
		if _, err := fixture.permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{
			UserEmail: "member@example.com", Permission: key, Effect: coreaccess.Deny,
			Scope: coreaccess.ProjectScope(fixture.projectID),
		}); err != nil {
			t.Fatal(err)
		}
	}

	for _, route := range []struct{ method, path string }{
		{http.MethodPost, base + "/start"},
		{http.MethodPost, base + "/stop"},
		{http.MethodPost, base + "/restart"},
		{http.MethodPost, base + "/repair-network"},
		{http.MethodGet, base + "/access"},
	} {
		response := fixture.do(t, "member@example.com", route.method, route.path, "")
		if response.Code == http.StatusOK {
			t.Fatalf("%s %s status = 200, want the service to deny the member", route.method, route.path)
		}
		if !strings.Contains(response.Body.String(), coreaccess.ErrDenied.Error()) {
			t.Fatalf("%s %s body = %s, want a permission denial", route.method, route.path, response.Body.String())
		}
	}
	added := fixture.do(t, "member@example.com", http.MethodPost, base+"/access", `{"email":"outsider@example.com"}`)
	if added.Code == http.StatusOK {
		t.Fatal("a denied member added access")
	}
	members, err := fixture.projects.ListAccess(adminContext(), service.ID(fixture.projectID))
	if err != nil || len(members) != 1 {
		t.Fatalf("members = %v, %v; want the list untouched", members, err)
	}

	// Other members and administrators are unaffected, and so is the same
	// member on other routes.
	if got := fixture.do(t, "admin@example.com", http.MethodPost, base+"/start", "").Code; got != http.StatusOK {
		t.Fatalf("administrator start status = %d, want %d", got, http.StatusOK)
	}
}

// Skipping HTTP does not skip authorization: a direct service call receives
// the same decision.
func TestDirectServiceCallsReceiveTheSameDecision(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	id := service.ID(fixture.projectID)
	memberContext := coreaccess.ContextWithActor(
		context.Background(), coreaccess.UserActor("member@example.com"),
	)
	outsiderContext := coreaccess.ContextWithActor(
		context.Background(), coreaccess.UserActor("outsider@example.com"),
	)

	if _, err := fixture.projects.Start(memberContext, id); err != nil {
		t.Fatalf("member Start() error = %v, want the empty-policy baseline to allow it", err)
	}
	if _, err := fixture.projects.Start(outsiderContext, id); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("non-member Start() error = %v, want ErrDenied", err)
	}
	if _, err := fixture.projects.Start(context.Background(), id); !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("Start() without an actor error = %v, want ErrActorRequired", err)
	}
	if _, err := fixture.projects.ListAccess(context.Background(), id); !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("ListAccess() without an actor error = %v, want ErrActorRequired", err)
	}

	if _, err := fixture.permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{
		UserEmail: "member@example.com", Permission: project.PermissionLifecycleManage,
		Effect: coreaccess.Deny, Scope: coreaccess.ProjectScope(fixture.projectID),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.projects.Stop(memberContext, id); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied member Stop() error = %v, want ErrDenied", err)
	}
	// Access management is a separate permission and stays allowed.
	if _, err := fixture.projects.ListAccess(memberContext, id); err != nil {
		t.Fatalf("ListAccess() error = %v, want the other permission unaffected", err)
	}

	// A permission service started again over the same stored policy reaches
	// the same decision. That the file store reloads the policy is the
	// store's own test.
	restarted := newPermissions(t, fixture.users, fixture.policy, newAccessStore(t, t.TempDir()))
	if err := restarted.Require(memberContext, coreaccess.Check{
		Permission: project.PermissionLifecycleManage,
		Scope:      coreaccess.ProjectScope(fixture.projectID),
	}); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("after restart error = %v, want ErrDenied", err)
	}
}

// Explicit allow adds a capability without touching membership visibility:
// the handler still refuses a non-member before the service is reached.
func TestExplicitAllowDoesNotBypassTheHandlersMembershipCheck(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	if _, err := fixture.permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{
		UserEmail: "outsider@example.com", Permission: project.PermissionLifecycleManage,
		Effect: coreaccess.Allow, Scope: coreaccess.ProjectScope(fixture.projectID),
	}); err != nil {
		t.Fatal(err)
	}

	response := fixture.do(t, "outsider@example.com", http.MethodPost, "/api/projects/"+fixture.projectID+"/start", "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestProjectShareManagementRequiresMembership(t *testing.T) {
	fixture := newMembershipRoutesFixture(t)
	path := "/api/projects/" + fixture.projectID + "/shares"
	for _, tc := range []struct {
		email  string
		status int
	}{
		{"", http.StatusUnauthorized}, {"outsider@example.com", http.StatusForbidden},
		{"member@example.com", http.StatusServiceUnavailable}, {"admin@example.com", http.StatusServiceUnavailable},
	} {
		// Only an authorized caller reaches the unavailable share handler in this fixture.
		response := fixture.do(t, tc.email, http.MethodPost, path, `{"port":3000}`)
		if response.Code != tc.status {
			t.Errorf("%q: got %d, want %d", tc.email, response.Code, tc.status)
		}
	}
}

// A platform-scoped deny on project creation refuses the request before the
// repository is touched.
func TestHTTPProjectCreationDenialLeavesRepositoryUntouched(t *testing.T) {
	f := newMembershipRoutesFixture(t)
	allowed := f.do(t, "member@example.com", "POST", "/api/projects", `{"name":"Allowed project"}`)
	if allowed.Code != 201 {
		t.Fatalf("allowed: %d %s", allowed.Code, allowed.Body)
	}
	before, err := f.projects.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{UserEmail: "member@example.com", Permission: project.PermissionCreate, Effect: coreaccess.Deny, Scope: coreaccess.PlatformScope()}); err != nil {
		t.Fatal(err)
	}
	denied := f.do(t, "member@example.com", "POST", "/api/projects", `{"name":"Denied project"}`)
	if denied.Code != 403 {
		t.Fatalf("denied: %d %s", denied.Code, denied.Body)
	}
	after, err := f.projects.List(context.Background())
	if err != nil || len(after) != len(before) {
		t.Fatalf("side effect: %v %v", after, err)
	}
}
