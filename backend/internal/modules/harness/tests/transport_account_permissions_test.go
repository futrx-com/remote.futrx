package tests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/quota"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspaceaccess/service"
)

// transportBaseHost is the platform host the routes fixture serves.
const transportBaseHost = "remote.example.test"

// transportAccountSource is a provider's saved accounts: a private one, the
// active one, and a team one.
type transportAccountSource struct{ auth.AccountController }

// AccountsSnapshot returns the two accounts.
func (transportAccountSource) AccountsSnapshot() auth.AccountsSnapshot {
	return auth.AccountsSnapshot{ActiveAccountID: "private", Items: []auth.Account{{ID: "private", Label: "private label", Email: "private@example.com"}, {ID: "team", Label: "Team"}}}
}

// transportAccountQuota reads both accounts' plans.
type transportAccountQuota struct{ provider service.ProviderID }

// Refresh does nothing.
func (transportAccountQuota) Refresh(context.Context) {}

// View returns a reading per account.
func (q transportAccountQuota) View() []quota.AccountView {
	return []quota.AccountView{{AccountQuota: quota.AccountQuota{Provider: string(q.provider), AccountID: "private"}}, {AccountQuota: quota.AccountQuota{Provider: string(q.provider), AccountID: "team"}}}
}

// History returns a reading per account the filter accepts.
func (q transportAccountQuota) History(_ context.Context, _ quota.HistoryQuery, allowed quota.AccountFilter) (quota.HistoryPage, error) {
	page := quota.HistoryPage{}
	for _, account := range q.View() {
		show, err := allowed(account.Provider, account.AccountID)
		if err != nil {
			return page, err
		}
		if show {
			page.Readings = append(page.Readings, quota.QuotaReading{Provider: account.Provider, AccountID: account.AccountID})
		}
	}
	return page, nil
}

func TestTransportAccountMetadataRoutesFilterWithRealMiddlewareAndPolicy(t *testing.T) {
	for _, provider := range []service.ProviderID{service.ProviderClaude, service.ProviderCodex, service.ProviderID("minimax"), service.ProviderKimi, service.ProviderAntigravity} {
		t.Run(string(provider), func(t *testing.T) { transportTestAccountMetadataRoutes(t, provider) })
	}
}

// transportTestAccountMetadataRoutes checks, behind the real auth
// middleware and permission policy, that a member sees only the accounts
// they may use, loses one when it is revoked, and never reaches the raw
// status or the permission targets.
func transportTestAccountMetadataRoutes(t *testing.T, provider service.ProviderID) {
	f := newTransportRoutesFixture(t)
	binding := auth.NewExternalBinding(provider).WithAccounts(transportAccountSource{})
	access := accountaccess.New(f.permissions, []auth.Binding{binding})
	mux := http.NewServeMux()
	transport.New(transport.Services{
		Bindings:      []auth.Binding{binding},
		Modules:       transportModules{{ID: provider, Label: string(provider), Auth: module.AuthExternal}},
		AccountAccess: access,
		Quota:         transportAccountQuota{provider: provider},
	}, transport.Config{}).RegisterRoutes(mux)
	f.handler = coremiddleware.NewAuth(transportSessions{f.auth}).Wrap(mux)
	if _, err := f.permissions.SetAssignment(transportAdminContext(), coreaccess.AssignmentInput{UserEmail: "member@example.com", Permission: auth.PermissionAccountUse, Effect: coreaccess.Allow, Scope: coreaccess.ProviderAccountScope(string(provider), "team")}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/agent-auth", "/api/agent-quota", "/api/agent-quota/history?runId=run-1"} {
		r := f.do(t, "member@example.com", "GET", path)
		if r.Code != 200 || strings.Contains(r.Body.String(), "private") || !strings.Contains(r.Body.String(), "team") {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body)
		}
	}
	for _, path := range []string{"/api/" + string(provider) + "/auth-status", "/api/admin/permissions/accounts"} {
		if r := f.do(t, "member@example.com", "GET", path); r.Code != 403 {
			t.Fatalf("%s must require management: %d %s", path, r.Code, r.Body)
		}
	}
	if r := f.do(t, "admin@example.com", "GET", "/api/admin/permissions/accounts"); r.Code != 200 || !strings.Contains(r.Body.String(), "private label") {
		t.Fatalf("admin targets: %d %s", r.Code, r.Body)
	}
	if _, err := f.permissions.SetAssignment(transportAdminContext(), coreaccess.AssignmentInput{UserEmail: "member@example.com", Permission: auth.PermissionAccountUse, Effect: coreaccess.Deny, Scope: coreaccess.ProviderAccountScope(string(provider), "team")}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/agent-auth", "/api/agent-quota", "/api/agent-quota/history?runId=run-1"} {
		r := f.do(t, "member@example.com", "GET", path)
		if r.Code != 200 || strings.Contains(r.Body.String(), "team") {
			t.Fatalf("revoked %s: %d %s", path, r.Code, r.Body)
		}
	}
}

// transportRoutesFixture is the auth service, the real permission service
// over a file store, and a project service that authorizes through it, with
// one project whose only member is member@example.com. Each test mounts its
// routes behind the auth middleware in handler.
type transportRoutesFixture struct {
	handler     http.Handler
	auth        *authservice.Service
	projects    *projectservice.Service
	permissions *coreaccess.Service
	projectID   string
}

// newTransportRoutesFixture builds the fixture in temporary folders.
func newTransportRoutesFixture(t *testing.T) transportRoutesFixture {
	t.Helper()
	opened, err := projectservice.Open(t.TempDir(), t.TempDir(), projectservice.ContainerDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	authService, err := authservice.Open(
		context.Background(),
		t.TempDir(),
		transportUserDirectory{
			"admin@example.com":    true,
			"member@example.com":   false,
			"outsider@example.com": false,
		},
		func(string, string, string) authservice.OAuthProvider { return transportOAuthProvider{} },
		"https://"+transportBaseHost,
		transportAuthOptions(),
	)
	if err != nil {
		t.Fatalf("open auth service: %v", err)
	}
	permissions := newTransportPermissions(t, t.TempDir(), authService, opened)
	projects := opened.With(projectservice.WithAuthorizer(permissions))
	created, err := projects.Create(
		transportAdminContext(), projectservice.CreateInput{Name: "Members Only"}, "member@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	return transportRoutesFixture{
		auth:        authService,
		projects:    projects,
		permissions: permissions,
		projectID:   string(created.ID),
	}
}

// newTransportPermissions returns the real permission service over a file
// store in dataDir, with the platform's permission definitions.
func newTransportPermissions(
	t *testing.T,
	dataDir string,
	authService *authservice.Service,
	projects *projectservice.Service,
) *coreaccess.Service {
	t.Helper()
	store, err := coreaccess.NewFileStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(), projectservice.PermissionDefinitions(), chatservice.PermissionDefinitions(), workspaceaccessservice.PermissionDefinitions(), auth.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(
		context.Background(), registry, store, authService, transportMembership{projects: projects},
	)
	if err != nil {
		t.Fatal(err)
	}
	return permissions
}

// do sends method path as email, signed in with a fresh session, or
// anonymously when email is empty.
func (f transportRoutesFixture) do(t *testing.T, email, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, nil)
	if email != "" {
		request.AddCookie(transportSignIn(t, f.auth, email))
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

// transportUserDirectory is an in-memory user directory: the map value is
// whether the account is an administrator.
type transportUserDirectory map[string]bool

// IsAdmin reports whether email is an administrator.
func (d transportUserDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d[email], nil
}

// IsRegistered reports whether email is in the directory.
func (d transportUserDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d[email]
	return ok, nil
}

// AddBootstrapAdmin does nothing.
func (transportUserDirectory) AddBootstrapAdmin(context.Context, string) error { return nil }

// FirstAdmin returns no administrator.
func (transportUserDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return nil, nil
}

// transportMembership adapts the project service's membership read to the
// permission service's membership port.
type transportMembership struct {
	projects *projectservice.Service
}

// HasAccess reports whether email is a member of projectID.
func (m transportMembership) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.projects.HasAccess(ctx, project.ID(projectID), coreaccess.NormalizeEmail(email))
}

// transportSessions reads the browser session through the auth service, as
// the auth module's transport does for the server's middleware.
type transportSessions struct{ auth *authservice.Service }

// Session returns the email and subject of the session r carries.
func (s transportSessions) Session(r *http.Request) (string, string, error) {
	session, err := s.auth.CurrentSession(r.Context(), transportSessionToken(r))
	if err != nil {
		return "", "", err
	}
	return session.Email, session.Sub, nil
}

// IsAdmin reports whether email is an administrator.
func (s transportSessions) IsAdmin(ctx context.Context, email string) (bool, error) {
	return s.auth.IsAdmin(ctx, email)
}

// IsRegistered reports whether email is a registered user.
func (s transportSessions) IsRegistered(ctx context.Context, email string) (bool, error) {
	return s.auth.IsRegistered(ctx, email)
}

// transportAdminContext is a context acting as the administrator.
func transportAdminContext() context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("admin@example.com"))
}

// transportOAuthProvider is a Google provider no test signs in through.
type transportOAuthProvider struct{}

// AuthCodeURL returns a fixed consent URL.
func (transportOAuthProvider) AuthCodeURL(string) string { return "https://accounts.example.test" }

// ExchangeUser returns no user.
func (transportOAuthProvider) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

// transportAuthOptions are the auth service's tunings, spelled out because
// Open rejects a zero TTL or count and a test only needs them to be valid.
func transportAuthOptions() authservice.Options {
	return authservice.Options{
		PendingLoginTTL:     5 * time.Minute,
		EnrollmentTTL:       10 * time.Minute,
		RecoveryCodeCount:   10,
		SessionHistoryLimit: 20,
		SetupTokenTTL:       30 * time.Minute,
	}
}
