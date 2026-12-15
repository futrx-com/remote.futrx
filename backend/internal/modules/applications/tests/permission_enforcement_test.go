package tests

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// permAuthorizer decides application permission checks from a table and
// records every check with the actor it was asked for.
type permAuthorizer struct {
	mu     sync.Mutex
	allow  map[coreaccess.Check]bool
	errs   map[coreaccess.Check]error
	checks []coreaccess.Check
	actors []string
}

func (a *permAuthorizer) Require(ctx context.Context, check coreaccess.Check) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks = append(a.checks, check)
	actor, _ := coreaccess.ActorFromContext(ctx)
	a.actors = append(a.actors, actor.Email)
	if err := a.errs[check]; err != nil {
		return err
	}
	if a.allow[check] {
		return nil
	}
	return coreaccess.ErrDenied
}

func (a *permAuthorizer) seen() []coreaccess.Check {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]coreaccess.Check(nil), a.checks...)
}

func permCheck(appID, action, projectID string) coreaccess.Check {
	scope := coreaccess.PlatformScope()
	if projectID != "" {
		scope = coreaccess.ProjectScope(projectID)
	}
	return coreaccess.Check{Permission: service.PermissionKey(appID, action), Scope: scope}
}

func permDeclared(actions ...string) []service.ApplicationPermission {
	out := make([]service.ApplicationPermission, 0, len(actions))
	for _, action := range actions {
		scope := applications.PermissionScopeProject
		name := action
		if len(action) > 2 && action[:2] == "p:" {
			name = action[2:]
			scope = applications.PermissionScopePlatform
		}
		out = append(out, service.ApplicationPermission{Action: name, Description: "d", Scope: scope})
	}
	return out
}

func permUser(email string) context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(email))
}

// permApp ships a backend and a UI and declares permissions.
func permApp(id string, permissions ...string) service.Application {
	return service.Application{
		ID: id, Name: id,
		Scopes:      []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
		Backend:     &service.ApplicationBackend{AgentTools: true},
		UI:          &service.ApplicationUI{},
		Permissions: permDeclared(permissions...),
	}
}

func permInstance(id, appID, projectID string) applications.Instance {
	scope := applications.Scope(applications.ScopeGlobal)
	if projectID != "" {
		scope = applications.ScopeProject
	}
	return applications.Instance{ID: id, ApplicationID: appID, Scope: scope, ProjectID: projectID, Status: applications.StatusRunning}
}

func permService(registry svcMapRegistry, store *svcFakeStore, host service.BackendHost, auth service.Authorizer, extra ...service.Option) *service.Service {
	options := append([]service.Option{service.WithBackendHost(host), service.WithAuthorizer(auth)}, extra...)
	return service.New(registry, store, nil, nil, nil, options...)
}

func TestWebAccessEnforcesDeclaredUseAtTheInstallationScope(t *testing.T) {
	useCheck := permCheck("notes", "project-use", "p1")
	hostCheck := permCheck("vault", "platform-use", "")
	registry := svcMapRegistry{
		"notes": permApp("notes", "project-use"),
		"vault": permApp("vault", "p:platform-use"),
	}
	store := &svcFakeStore{
		global:    []applications.Instance{permInstance("notes-g", "notes", ""), permInstance("vault-g", "vault", "")},
		byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1"), permInstance("vault-p", "vault", "p1")}},
	}
	for _, tc := range []struct {
		name    string
		auth    *permAuthorizer
		wantErr error
	}{
		{"granted", &permAuthorizer{allow: map[coreaccess.Check]bool{useCheck: true}}, nil},
		{"denied", &permAuthorizer{}, applications.ErrAccessDenied},
		{"unregistered key is a denial", &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: fmt.Errorf("%w: gone", coreaccess.ErrUnknownPermission)}}, applications.ErrAccessDenied},
		{"unsupported scope is a denial", &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: coreaccess.ErrInvalidScope}}, applications.ErrAccessDenied},
		{"store failure is a denial", &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: errors.New("disk")}}, applications.ErrAccessDenied},
		{"no actor", &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: coreaccess.ErrActorRequired}}, applications.ErrAccessUnauthenticated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := permService(registry, store, &svcRecordingHost{}, tc.auth)
			for _, call := range []func(context.Context, string) error{s.RequireWebAccess, s.AuthorizeWeb} {
				err := call(permUser("u@example.com"), "notes-p")
				if tc.wantErr == nil && err != nil || tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if errors.Is(err, applications.ErrAccessInvalid) {
					t.Fatalf("evaluation error leaked as a malformed check: %v", err)
				}
			}
		})
	}

	// Only the action matching the installation's scope is consulted.
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{hostCheck: true}}
	s := permService(registry, store, &svcRecordingHost{}, auth)
	ctx := permUser("u@example.com")
	for _, id := range []string{"notes-g", "vault-p"} { // declares only the other scope's action
		if err := s.RequireWebAccess(ctx, id); err != nil {
			t.Fatalf("%s = %v, want unchanged access", id, err)
		}
	}
	if len(auth.seen()) != 0 {
		t.Fatalf("checks = %v, want none", auth.seen())
	}
	if err := s.RequireWebAccess(ctx, "vault-g"); err != nil {
		t.Fatalf("vault-g = %v", err)
	}
	if got := auth.seen(); !reflect.DeepEqual(got, []coreaccess.Check{hostCheck}) {
		t.Fatalf("checks = %v, want the platform-use check", got)
	}
}

func TestWebAccessDecisionsOnDeclaredUseAreAudited(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	audit := &svcAuditRecorder{}
	s := permService(registry, store, &svcRecordingHost{}, &permAuthorizer{}, service.WithAudit(audit))
	if err := s.RequireWebAccess(permUser("U@example.com"), "notes-p"); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatal(err)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("entries = %+v", audit.entries)
	}
	entry := audit.entries[0]
	if entry.Action != "application.open" || entry.OK || entry.Error != "application access denied" || entry.Actor.Email != "u@example.com" || entry.Target.ID != "p1" || entry.Meta["applicationId"] != "notes" {
		t.Fatalf("entry = %+v", entry)
	}
}

// AP-7: an application declaring neither reserved action, or only the other
// scope's, is not changed, whether or not an authorizer is configured.
func TestApplicationsWithoutReservedActionsAreUnchanged(t *testing.T) {
	registry := svcMapRegistry{
		"plain":  permApp("plain"),
		"shares": permApp("shares", "share"),
	}
	store := &svcFakeStore{
		global:    []applications.Instance{permInstance("plain-g", "plain", ""), permInstance("shares-g", "shares", "")},
		byProject: map[string][]applications.Instance{"p1": {permInstance("plain-p", "plain", "p1"), permInstance("shares-p", "shares", "p1")}},
	}
	host := &svcRecordingHost{}
	auth := &permAuthorizer{}
	for _, authorizer := range []service.Authorizer{auth, nil} {
		var s *service.Service
		if authorizer == nil {
			s = service.New(registry, store, nil, nil, nil, service.WithBackendHost(host))
		} else {
			s = permService(registry, store, host, authorizer)
		}
		for _, id := range []string{"plain-g", "plain-p", "shares-g", "shares-p"} {
			if err := s.RequireWebAccess(permUser("u@example.com"), id); err != nil {
				t.Fatalf("web %s = %v", id, err)
			}
			if _, err := s.CallBackend(permUser("u@example.com"), id, api.Request{Method: "GET", Path: "x"}, svcCaller("u@example.com", false)); err != nil {
				t.Fatalf("backend %s = %v", id, err)
			}
			if _, err := s.DescribeBackend(permUser("u@example.com"), id, svcCaller("u@example.com", false)); err != nil {
				t.Fatalf("describe %s = %v", id, err)
			}
		}
	}
	// The only decisions asked for are the declared "share" actions stamped on
	// the caller; nothing gated an installation.
	for _, check := range auth.seen() {
		if check.Permission != service.PermissionKey("shares", "share") {
			t.Fatalf("unexpected check %v", check)
		}
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	for _, request := range host.requests {
		if request.Caller.Permissions != nil {
			t.Fatalf("caller permissions = %v, want none stamped on an ungranted app", request.Caller.Permissions)
		}
	}
}

// A bare "use" or "host-use" is an ordinary action, not a reserved one: an
// application declaring only those is open even to a caller denied everything.
func TestBareUseAndHostUseDoNotGate(t *testing.T) {
	registry := svcMapRegistry{
		"usey":  permApp("usey", "use", "p:host-use"),
		"hosty": permApp("hosty", "host-use", "p:use"),
	}
	store := &svcFakeStore{
		global: []applications.Instance{permInstance("usey-g", "usey", ""), permInstance("hosty-g", "hosty", "")},
		byProject: map[string][]applications.Instance{"p1": {
			permInstance("usey-p", "usey", "p1"), permInstance("hosty-p", "hosty", "p1"),
		}},
	}
	auth := &permAuthorizer{}
	s := permService(registry, store, &svcRecordingHost{}, auth)
	ids := []string{"usey-g", "usey-p", "hosty-g", "hosty-p"}
	for _, id := range ids {
		if err := s.RequireWebAccess(permUser("u@example.com"), id); err != nil {
			t.Fatalf("web %s = %v", id, err)
		}
	}
	if got := auth.seen(); len(got) != 0 {
		t.Fatalf("web access made checks %v, want none", got)
	}
	for _, id := range ids {
		if _, err := s.CallBackend(permUser("u@example.com"), id, api.Request{Method: "GET", Path: "x"}, svcCaller("u@example.com", false)); err != nil {
			t.Fatalf("backend %s = %v", id, err)
		}
		if _, err := s.DescribeBackend(permUser("u@example.com"), id, svcCaller("u@example.com", false)); err != nil {
			t.Fatalf("describe %s = %v", id, err)
		}
	}
}

func TestBackendCallsRequireDeclaredUse(t *testing.T) {
	useCheck := permCheck("notes", "project-use", "p1")
	registry := svcMapRegistry{"notes": permApp("notes", "project-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	request := api.Request{Method: "GET", Path: "x"}
	caller := svcCaller("u@example.com", false)

	for _, tc := range []struct {
		name string
		auth *permAuthorizer
		want error
	}{
		{"granted", &permAuthorizer{allow: map[coreaccess.Check]bool{useCheck: true}}, nil},
		{"denied", &permAuthorizer{}, applications.ErrAccessDenied},
		{"unregistered", &permAuthorizer{errs: map[coreaccess.Check]error{useCheck: coreaccess.ErrUnknownPermission}}, applications.ErrAccessDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := &svcRecordingHost{}
			s := permService(registry, store, host, tc.auth)
			_, callErr := s.CallBackend(permUser("u@example.com"), "notes-p", request, caller)
			_, describeErr := s.DescribeBackend(permUser("u@example.com"), "notes-p", caller)
			for _, err := range []error{callErr, describeErr} {
				if tc.want == nil && err != nil || tc.want != nil && !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want %v", err, tc.want)
				}
			}
			if tc.want != nil && len(host.ensuredIDs()) != 0 {
				t.Fatal("a denied call reached the backend")
			}
		})
	}

	// backend.access still applies in front of the declared action.
	locked := permApp("notes", "project-use")
	locked.Backend.Access = applications.BackendAccessAdmin
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{useCheck: true}}
	s := permService(svcMapRegistry{"notes": locked}, store, &svcRecordingHost{}, auth)
	if _, err := s.CallBackend(permUser("u@example.com"), "notes-p", request, caller); !errors.Is(err, applications.ErrBackendAccess) {
		t.Fatalf("non-admin on an admin backend = %v", err)
	}
}

// AP-8
func TestCallerPermissionsAreTheCallersGrantsOfThisApplicationAtThisScope(t *testing.T) {
	registry := svcMapRegistry{
		"notes":  permApp("notes", "project-use", "share", "delete", "p:platform-use", "p:audit"),
		"others": permApp("others", "project-use", "share"),
	}
	store := &svcFakeStore{
		global:    []applications.Instance{permInstance("notes-g", "notes", "")},
		byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}},
	}
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{
		permCheck("notes", "project-use", "p1"): true,
		permCheck("notes", "share", "p1"):       true,
		permCheck("notes", "audit", ""):         true,
		permCheck("notes", "platform-use", ""):  true,
		permCheck("others", "share", "p1"):      true, // another application's key
		permCheck("notes", "delete", "other"):   true, // another project
	}}
	host := &svcRecordingHost{}
	s := permService(registry, store, host, auth)
	// The browser tried to claim grants; the host replaces them.
	forged := api.Request{Method: "GET", Path: "x", Caller: api.Caller{Email: "evil", IsAdmin: true, Permissions: []string{"delete", "app.others.share"}}}

	if _, err := s.CallBackend(permUser("u@example.com"), "notes-p", forged, svcCaller("u@example.com", false)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CallBackend(permUser("u@example.com"), "notes-g", forged, svcCaller("u@example.com", false)); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	got := []api.Caller{host.requests[0].Caller, host.requests[1].Caller}
	host.mu.Unlock()
	if want := []string{"project-use", "share"}; !reflect.DeepEqual(got[0].Permissions, want) || got[0].Email != "u@example.com" || got[0].IsAdmin {
		t.Fatalf("project caller = %+v, want permissions %v", got[0], want)
	}
	if want := []string{"audit", "platform-use"}; !reflect.DeepEqual(got[1].Permissions, want) {
		t.Fatalf("global caller permissions = %v, want %v", got[1].Permissions, want)
	}
	if !got[0].Can("share") || got[0].Can("delete") || got[0].Can("app.notes.share") || got[1].Can("share") {
		t.Fatalf("Can disagrees with Permissions: %+v %+v", got[0], got[1])
	}
	for _, check := range auth.seen() {
		if check.Scope == coreaccess.PlatformScope() && check.Permission == service.PermissionKey("notes", "share") {
			t.Fatalf("a project action was evaluated at platform scope: %v", check)
		}
	}
}

func TestAdministratorsHoldEveryApplicableDeclaredAction(t *testing.T) {
	registry := svcMapRegistry{"notes": permApp("notes", "project-use", "share", "p:platform-use")}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {permInstance("notes-p", "notes", "p1")}}}
	allowAll := &permAuthorizer{allow: map[coreaccess.Check]bool{
		permCheck("notes", "project-use", "p1"): true, permCheck("notes", "share", "p1"): true, permCheck("notes", "platform-use", ""): true,
	}}
	host := &svcRecordingHost{}
	s := permService(registry, store, host, allowAll)
	if _, err := s.CallBackend(permUser("admin@example.com"), "notes-p", api.Request{Path: "x"}, svcCaller("admin@example.com", true)); err != nil {
		t.Fatal(err)
	}
	host.mu.Lock()
	defer host.mu.Unlock()
	if want := []string{"project-use", "share"}; !reflect.DeepEqual(host.requests[0].Caller.Permissions, want) {
		t.Fatalf("admin permissions = %v, want %v (project scope only)", host.requests[0].Caller.Permissions, want)
	}
}

func TestVisibleUIExtensionsOmitInstallationsTheCallerMayNotUse(t *testing.T) {
	accounts, projects := svcVisibilityFixture()
	registry := svcMapRegistry{
		"gated": permApp("gated", "project-use"),
		"hosty": permApp("hosty", "p:platform-use"),
		"open":  permApp("open"),
	}
	store := &svcFakeStore{
		global: []applications.Instance{permInstance("gated-g", "gated", ""), permInstance("hosty-g", "hosty", ""), permInstance("open-g", "open", "")},
		byProject: map[string][]applications.Instance{
			"p2": {permInstance("gated-p2", "gated", "p2"), permInstance("open-p2", "open", "p2")},
		},
	}
	ids := func(extensions []service.UIExtension) (out []string) {
		for _, extension := range extensions {
			out = append(out, extension.Application.ID)
		}
		return out
	}
	build := func(auth service.Authorizer) *service.Service {
		return permService(registry, store, &svcRecordingHost{}, auth, service.WithProjectVisibility(accounts, projects))
	}
	ctx := permUser("member@example.com")
	member := svcCaller("member@example.com", false)

	denied, err := build(&permAuthorizer{}).VisibleUIExtensions(ctx, member)
	if err != nil || !reflect.DeepEqual(ids(denied), []string{"gated", "open"}) {
		// gated-g is global and declares only the project action: unchanged.
		t.Fatalf("denied = %v, %v", ids(denied), err)
	}
	for _, extension := range denied {
		if extension.Application.ID == "gated" && (len(extension.ProjectIDs) != 0 || !extension.Global) {
			t.Fatalf("the denied project installation still contributes: %+v", extension)
		}
		if extension.Application.ID == "hosty" {
			t.Fatal("hosty global installation shown without platform-use")
		}
	}
	granted, err := build(&permAuthorizer{allow: map[coreaccess.Check]bool{permCheck("gated", "project-use", "p2"): true, permCheck("hosty", "platform-use", ""): true}}).VisibleUIExtensions(ctx, member)
	if err != nil || !reflect.DeepEqual(ids(granted), []string{"gated", "hosty", "open"}) {
		t.Fatalf("granted = %v, %v", ids(granted), err)
	}
	errored, err := build(&permAuthorizer{errs: map[coreaccess.Check]error{permCheck("hosty", "platform-use", ""): coreaccess.ErrUnknownPermission}}).VisibleUIExtensions(ctx, member)
	if err != nil || len(ids(errored)) != 2 {
		t.Fatalf("evaluation error must hide the installation, not fail the list: %v, %v", ids(errored), err)
	}
}

func TestAgentToolsRequireDeclaredUseAndActAsTheTurnUser(t *testing.T) {
	useCheck := permCheck("reminders", "project-use", "project")
	f := svcNewRuntimeFixture(t)
	app := f.registry["reminders"]
	app.Permissions = permDeclared("project-use", "share")
	f.registry["reminders"] = app
	build := func(auth service.Authorizer) *service.Service {
		s := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host), service.WithAuthorizer(auth),
			service.WithAgentRuntime(context.Background(), f.dependencies()), service.WithAgentToolURL("https://remote.test"))
		t.Cleanup(s.Close)
		return s
	}
	issue := func(s *service.Service) (runservice.ApplicationToolAccess, error) {
		return s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{
			Actor: runservice.Actor{Email: "Owner@example.com"}, ChatID: "chat", ProjectID: "project",
		})
	}

	// Denied: the tool is not exposed (build-monitor, which declares nothing, is).
	denyAuth := &permAuthorizer{}
	access, err := issue(build(denyAuth))
	if err != nil || access.Env["REMOTE_APPLICATION_GRANT"] == "" {
		t.Fatalf("issue: %+v %v", access, err)
	}
	s := build(denyAuth)
	access, _ = issue(s)
	token := access.Env["REMOTE_APPLICATION_GRANT"]
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", api.Request{Method: "POST", Path: "c"}); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("denied reminders call = %v, want ErrAgentAccess", err)
	}
	if _, err := s.CallAgentApplication(context.Background(), token, "build-monitor", api.Request{Method: "POST", Path: "c"}); err != nil {
		t.Fatalf("an application declaring nothing is unchanged: %v", err)
	}

	// Granted: callable, decided for the turn's user, stamped on the caller.
	grantAuth := &permAuthorizer{allow: map[coreaccess.Check]bool{useCheck: true, permCheck("reminders", "share", "project"): true}}
	s = build(grantAuth)
	access, _ = issue(s)
	token = access.Env["REMOTE_APPLICATION_GRANT"]
	f.host.mu.Lock()
	f.host.requests = nil
	f.host.mu.Unlock()
	if _, err := s.CallAgentApplication(context.Background(), token, "reminders", api.Request{Method: "POST", Path: "c"}); err != nil {
		t.Fatalf("granted call: %v", err)
	}
	grantAuth.mu.Lock()
	for _, actor := range grantAuth.actors {
		if actor != "owner@example.com" {
			t.Errorf("checked for %q, want the turn's user", actor)
		}
	}
	grantAuth.mu.Unlock()
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	if got := f.host.requests[0].Caller.Permissions; !reflect.DeepEqual(got, []string{"project-use", "share"}) {
		t.Fatalf("agent caller permissions = %v", got)
	}
}

func TestAgentToolsAreNotExposedWhenUseIsDenied(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	for id, app := range f.registry {
		app.Permissions = permDeclared("project-use")
		f.registry[id] = app
	}
	s := service.New(f.registry, f.store, nil, nil, nil, service.WithBackendHost(f.host), service.WithAuthorizer(&permAuthorizer{}),
		service.WithAgentRuntime(context.Background(), f.dependencies()), service.WithAgentToolURL("https://remote.test"))
	t.Cleanup(s.Close)
	access, err := s.IssueApplicationTools(context.Background(), runservice.ApplicationToolRequest{
		Actor: runservice.Actor{Email: "owner@example.com"}, ChatID: "chat", ProjectID: "project",
	})
	if err != nil || len(access.Env) != 0 {
		t.Fatalf("access = %+v, %v; want no tools when every installation is denied", access, err)
	}
}

// The transport answers a declared-action denial 403 and a missing actor 401
// on every entry point, and never 400 or 500.
func TestDeclaredUseDenialsAreAnsweredForbidden(t *testing.T) {
	scopes := []applications.Scope{applications.ScopeGlobal, applications.ScopeProject}
	app := service.Application{ID: "kv", Name: "KV", Scopes: scopes, Backend: &service.ApplicationBackend{}, Permissions: permDeclared("project-use")}
	registry := httpNewRegistry(app)
	store := httpNewStore(applications.Instance{ID: "pinst", ApplicationID: "kv", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning})
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"denied", coreaccess.ErrDenied, http.StatusForbidden},
		{"unregistered key", coreaccess.ErrUnknownPermission, http.StatusForbidden},
		{"unsupported scope", coreaccess.ErrInvalidScope, http.StatusForbidden},
		{"no actor", coreaccess.ErrActorRequired, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := &permAuthorizer{errs: map[coreaccess.Check]error{permCheck("kv", "project-use", "p1"): tc.err}}
			host := &httpBackendHost{response: api.Text(http.StatusOK, "ok")}
			handler := transport.New(service.New(registry, store, nil, nil, nil, service.WithBackendHost(host), service.WithAuthorizer(auth)))
			for _, target := range []string{"/api/projects/p1/applications/pinst/backend", "/api/projects/p1/applications/pinst/backend/kv/x"} {
				recorder := httpServeProject(handler, httpRequest(http.MethodGet, target, "", httpMember))
				if recorder.Code != tc.want {
					t.Fatalf("%s = %d, want %d: %s", target, recorder.Code, tc.want, recorder.Body)
				}
			}
			if ensured, called, _ := host.seen(); ensured+called != 0 {
				t.Fatal("a refused request reached the backend")
			}
		})
	}
}

// An installation whose application the catalog cannot name is not admitted:
// its permissions may have been removed with it. Without a registry too.
func TestWebAccessFailsClosedForAnInstallationWithoutAnApplication(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{permInstance("ghost-g", "ghost", ""), permInstance("plain-g", "plain", "")}}
	auth := &permAuthorizer{}
	for name, registry := range map[string]service.Registry{
		"missing from the catalog": svcMapRegistry{"plain": permApp("plain")},
		"no registry":              nil,
	} {
		s := service.New(registry, store, nil, nil, nil, service.WithAuthorizer(auth))
		if err := s.RequireWebAccess(permUser("u@example.com"), "ghost-g"); !errors.Is(err, applications.ErrNotFound) {
			t.Errorf("%s: err = %v, want ErrNotFound", name, err)
		}
	}
	// An application that exists and declares no reserved action is unchanged.
	s := service.New(svcMapRegistry{"plain": permApp("plain")}, store, nil, nil, nil, service.WithAuthorizer(auth))
	if err := s.RequireWebAccess(permUser("u@example.com"), "plain-g"); err != nil {
		t.Fatalf("plain app = %v", err)
	}
}

// A gated web application is guarded at every way in: the launch redirect,
// the application origin, and a WebSocket upgrade on that origin. A refusal
// never reaches the application.
func TestGatedWebApplicationIsGuardedOnEveryRoute(t *testing.T) {
	var hits int32
	var mu sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		fmt.Fprint(w, "APPLICATION")
	}))
	defer upstream.Close()
	const gatedHost = "gated--project.remote.test"
	useCheck := permCheck("gated", "project-use", "p")

	upgrade := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "https://"+gatedHost+"/socket", nil)
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Upgrade", "websocket")
		return r
	}
	routes := map[string]func() *http.Request{
		"launch": func() *http.Request {
			return httptest.NewRequest(http.MethodGet, "https://remote.test/apps/project/gated/", nil)
		},
		"host":    func() *http.Request { return httptest.NewRequest(http.MethodGet, "https://"+gatedHost+"/", nil) },
		"upgrade": upgrade,
	}
	for _, tc := range []struct {
		name    string
		check   error
		allow   bool
		status  int
		reaches bool
	}{
		{"denied", nil, false, http.StatusForbidden, false},
		{"unregistered key", coreaccess.ErrUnknownPermission, false, http.StatusForbidden, false},
		{"no actor", coreaccess.ErrActorRequired, false, http.StatusUnauthorized, false},
		{"granted", nil, true, 0, true},
	} {
		for route, build := range routes {
			t.Run(tc.name+"/"+route, func(t *testing.T) {
				setup := webNewSetup(t, upstream)
				gated := service.Application{ID: "gated", Scopes: []applications.Scope{applications.ScopeProject},
					Web: &service.ApplicationWeb{Port: 8500, Subdomain: "gated"}, Permissions: permDeclared("project-use")}
				setup.registry = httpNewRegistry(gated)
				_ = setup.store.Put(context.Background(), applications.Instance{ID: "g1", ApplicationID: "gated", Scope: applications.ScopeProject, ProjectID: "p", Status: applications.StatusRunning})
				auth := &permAuthorizer{allow: map[coreaccess.Check]bool{useCheck: tc.allow}}
				if tc.check != nil {
					auth.errs = map[coreaccess.Check]error{useCheck: tc.check}
				}
				setup.svc = service.New(setup.registry, setup.store, nil, nil, nil,
					service.WithProjectVisibility(setup.accounts, setup.projects), service.WithAuthorizer(auth))
				mu.Lock()
				hits = 0
				mu.Unlock()

				request := build()
				request.AddCookie(&http.Cookie{Name: webSessionCookie, Value: httpMember})
				recorder := httpServe(setup.handler(), request)
				mu.Lock()
				reached := hits > 0
				mu.Unlock()
				if tc.reaches {
					if recorder.Code == http.StatusForbidden || recorder.Code == http.StatusUnauthorized {
						t.Fatalf("granted request refused: %d", recorder.Code)
					}
					if route != "launch" && !reached {
						t.Fatal("granted request was not proxied")
					}
					return
				}
				if recorder.Code != tc.status || reached {
					t.Fatalf("status = %d reached = %v, want %d and nothing proxied", recorder.Code, reached, tc.status)
				}
			})
		}
	}
}
