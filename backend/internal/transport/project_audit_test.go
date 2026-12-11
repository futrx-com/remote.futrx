package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	projecttransport "github.com/futrx-com/remote.futrx.com/internal/features/project/transport"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// TestProjectCreateIsAudited is the end-to-end check on the whole path the
// feature rests on: the auth middleware resolves the caller onto the request
// context, the project service records against it, the file store appends a
// JSONL line, and the admin read API returns it.
func TestProjectCreateIsAudited(t *testing.T) {
	mux, auth, auditLog := newAuditTestHandler(t)

	projectStores, err := projectstorage.OpenRepositories(t.TempDir(), t.TempDir())
	repo := projectStores.Projects
	if err != nil {
		t.Fatalf("project store: %v", err)
	}
	projects := projectservice.New(
		repo,
		projectservice.ContainerDependencies{},
		nil,
		nil,
		projectservice.WithAudit(auditLog),
		projectservice.WithAuthorizer(auditPermissions(t, auth, &memoryProjectAccess{members: map[projectservice.ID][]string{}})),
	)
	projecttransport.New(projects, projecttransport.Config{PublicHostname: "remote.futrx.com"}).RegisterRoutes(mux)

	handler := httpmiddleware.NewAuth(auth).
		RequireLocalAdminSetup(func() bool { return true }).
		RequireProviderLogin(func() bool { return true }).
		Wrap(mux)

	session := auditSession(t, auth, "admin@example.com", "local-admin")
	createReq := httptest.NewRequest(http.MethodPost, "/api/projects", strings.NewReader(`{"name":"Audited Project"}`))
	createReq.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	createReq.Header.Set("X-Forwarded-For", "203.0.113.11")
	createReq.Header.Set("User-Agent", "integration-test/1.0")
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project = %d (%s)", createRec.Code, createRec.Body.String())
	}
	var created projectservice.Meta
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode project: %v", err)
	}

	queryReq := httptest.NewRequest(http.MethodGet, "/api/admin/audit?action=project.create", nil)
	queryReq.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	queryRec := httptest.NewRecorder()
	handler.ServeHTTP(queryRec, queryReq)
	if queryRec.Code != http.StatusOK {
		t.Fatalf("audit query = %d (%s)", queryRec.Code, queryRec.Body.String())
	}

	var page serviceaudit.Page
	if err := json.Unmarshal(queryRec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode audit page: %v", err)
	}
	if len(page.Entries) != 1 {
		t.Fatalf("audit entries = %d, want exactly the project create", len(page.Entries))
	}

	entry := page.Entries[0]
	if entry.Action != serviceaudit.ActionProjectCreate {
		t.Fatalf("action = %q", entry.Action)
	}
	if !entry.OK || entry.Error != "" {
		t.Fatalf("entry = %+v, want a success", entry)
	}
	if entry.Actor.Email != "admin@example.com" || !entry.Actor.IsAdmin {
		t.Fatalf("actor = %+v, want the session admin", entry.Actor)
	}
	if entry.Actor.Sub != "local-admin" {
		t.Fatalf("actor sub = %q, want the session subject", entry.Actor.Sub)
	}
	if entry.Target.Type != serviceaudit.TargetProject || entry.Target.ID != string(created.ID) {
		t.Fatalf("target = %+v, want the created project", entry.Target)
	}
	if entry.Target.Name != "Audited Project" {
		t.Fatalf("target name = %q", entry.Target.Name)
	}
	if entry.IP != "203.0.113.11" || entry.UserAgent != "integration-test/1.0" {
		t.Fatalf("request fields = %q/%q", entry.IP, entry.UserAgent)
	}
	if entry.Meta["slug"] != created.Slug {
		t.Fatalf("meta slug = %v, want %q", entry.Meta["slug"], created.Slug)
	}
	if entry.At.IsZero() {
		t.Fatal("entry has no timestamp")
	}
}

// TestProjectMemberRemovalIsAudited pins the action that used to discard the
// caller identity outright ("available for future audit logging").
func TestProjectMemberRemovalIsAudited(t *testing.T) {
	mux, auth, auditLog := newAuditTestHandler(t)

	projectStores, err := projectstorage.OpenRepositories(t.TempDir(), t.TempDir())
	repo := projectStores.Projects
	if err != nil {
		t.Fatalf("project store: %v", err)
	}
	access := &memoryProjectAccess{members: map[projectservice.ID][]string{}}
	projects := projectservice.New(
		repo,
		projectservice.ContainerDependencies{},
		nil,
		access,
		projectservice.WithAudit(auditLog),
		projectservice.WithAuthorizer(auditPermissions(t, auth, &memoryProjectAccess{members: map[projectservice.ID][]string{}})),
	)
	projecttransport.New(projects, projecttransport.Config{PublicHostname: "remote.futrx.com"}).RegisterRoutes(mux)

	handler := httpmiddleware.NewAuth(auth).
		RequireLocalAdminSetup(func() bool { return true }).
		RequireProviderLogin(func() bool { return true }).
		Wrap(mux)
	session := auditSession(t, auth, "admin@example.com", "local-admin")

	createReq := httptest.NewRequest(http.MethodPost, "/api/projects", strings.NewReader(`{"name":"Shared"}`))
	createReq.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	createRec := httptest.NewRecorder()
	handler.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create project = %d (%s)", createRec.Code, createRec.Body.String())
	}
	var created projectservice.Meta
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode project: %v", err)
	}

	removeReq := httptest.NewRequest(
		http.MethodDelete,
		"/api/projects/"+string(created.ID)+"/access/admin%40example.com",
		nil,
	)
	removeReq.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	removeRec := httptest.NewRecorder()
	handler.ServeHTTP(removeRec, removeReq)
	if removeRec.Code != http.StatusOK {
		t.Fatalf("remove member = %d (%s)", removeRec.Code, removeRec.Body.String())
	}

	queryReq := httptest.NewRequest(
		http.MethodGet,
		"/api/admin/audit?action=project.member.remove&target="+string(created.ID),
		nil,
	)
	queryReq.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	queryRec := httptest.NewRecorder()
	handler.ServeHTTP(queryRec, queryReq)

	var page serviceaudit.Page
	if err := json.Unmarshal(queryRec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode audit page: %v", err)
	}
	if len(page.Entries) != 1 {
		t.Fatalf("audit entries = %d, want the membership removal", len(page.Entries))
	}
	if got := page.Entries[0].Meta["member"]; got != "admin@example.com" {
		t.Fatalf("meta member = %v, want the removed address", got)
	}
	if page.Entries[0].Actor.Email != "admin@example.com" {
		t.Fatalf("actor = %+v, want the caller who removed the member", page.Entries[0].Actor)
	}
}

// memoryProjectAccess is an in-test membership store; the file-backed one is
// covered by its own package tests.
type memoryProjectAccess struct {
	members map[projectservice.ID][]string
}

func (a *memoryProjectAccess) List(_ context.Context, id projectservice.ID) ([]string, error) {
	return append([]string(nil), a.members[id]...), nil
}

func (a *memoryProjectAccess) Add(_ context.Context, id projectservice.ID, email string) error {
	a.members[id] = append(a.members[id], email)
	return nil
}

func (a *memoryProjectAccess) Remove(_ context.Context, id projectservice.ID, email string) error {
	kept := make([]string, 0, len(a.members[id]))
	for _, member := range a.members[id] {
		if member != email {
			kept = append(kept, member)
		}
	}
	a.members[id] = kept
	return nil
}

func (a *memoryProjectAccess) Set(_ context.Context, id projectservice.ID, emails []string) error {
	a.members[id] = append([]string(nil), emails...)
	return nil
}

func (a *memoryProjectAccess) Has(_ context.Context, id projectservice.ID, email string) (bool, error) {
	for _, member := range a.members[id] {
		if member == email {
			return true, nil
		}
	}
	return false, nil
}

func (a *memoryProjectAccess) DeleteAll(_ context.Context, id projectservice.ID) error {
	delete(a.members, id)
	return nil
}

// The audit test fixture: an auth service over the legacy auth stores and
// the audit admin routes over a log in a temporary folder.

type auditTestDirectory struct {
	admins map[string]bool
}

func (d auditTestDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d.admins[email], nil
}

func (d auditTestDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d.admins[email]
	return ok, nil
}

func (auditTestDirectory) AddBootstrapAdmin(context.Context, string) error { return nil }

func (auditTestDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return &authservice.UserDirectoryEntry{Email: "admin@example.com"}, nil
}

type auditTestOAuth struct{}

func (auditTestOAuth) AuthCodeURL(string) string { return "https://accounts.example.com" }
func (auditTestOAuth) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

func newAuditTestHandler(t *testing.T) (*http.ServeMux, *authservice.Service, *serviceaudit.Service) {
	t.Helper()
	authStore, twoFactorStore, sessionRegistryStore, err := stores.NewAuthStores(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := authservice.New(
		context.Background(),
		authStore,
		auditTestDirectory{admins: map[string]bool{
			"admin@example.com":  true,
			"member@example.com": false,
		}},
		func(string, string, string) authservice.OAuthProvider { return auditTestOAuth{} },
		"https://remote.example.com",
		[]byte("test-session-key"),
		twoFactorStore,
		sessionRegistryStore,
		authservice.Options{
			PendingLoginTTL:     5 * time.Minute,
			EnrollmentTTL:       10 * time.Minute,
			RecoveryCodeCount:   10,
			SessionHistoryLimit: 20,
			SetupTokenTTL:       30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatalf("New auth service: %v", err)
	}
	store, err := serviceaudit.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("New audit store: %v", err)
	}
	auditLog := serviceaudit.New(store)
	mux := http.NewServeMux()
	serviceaudit.NewHandler(auditLog, serviceaudit.HandlerConfig{}).RegisterRoutes(mux)
	return mux, auth, auditLog
}

func auditSession(t *testing.T, auth *authservice.Service, email, sub string) string {
	t.Helper()
	cookie, err := auth.IssueSession(context.Background(), authservice.User{Email: email, Sub: sub}, authfeature.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatal(err)
	}
	return cookie
}

// auditPermissions is the real permission service over a file store, with
// every permission the server registers, reading membership from access.
func auditPermissions(t *testing.T, auth *authservice.Service, access projectservice.AccessRepository) *coreaccess.Service {
	t.Helper()
	store, err := coreaccess.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(), projectservice.PermissionDefinitions(), chatservice.PermissionDefinitions(),
		workspaceaccessservice.PermissionDefinitions(), harnessauth.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(context.Background(), registry, store, auth, adminMembership{access: access})
	if err != nil {
		t.Fatal(err)
	}
	return permissions
}
