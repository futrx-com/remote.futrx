// Shared fixture for the legacy handler tests that still need the project
// routes behind the real auth middleware: chat, harness accounts, and the
// permission administration API. The project routes' own tests live in
// features/project/tests.

package httphandlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/stores"

	"github.com/futrx-com/remote.futrx.com/internal/app"
	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filepermissions"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// membershipUserDirectory is an in-memory user directory: the map value is
// whether the account is an administrator.
type membershipUserDirectory map[string]bool

func (d membershipUserDirectory) IsAdmin(_ context.Context, email string) (bool, error) {
	return d[email], nil
}

func (d membershipUserDirectory) IsRegistered(_ context.Context, email string) (bool, error) {
	_, ok := d[email]
	return ok, nil
}

func (membershipUserDirectory) AddBootstrapAdmin(context.Context, string) error { return nil }

func (membershipUserDirectory) FirstAdmin(context.Context) (*authservice.UserDirectoryEntry, error) {
	return nil, nil
}

type membershipRoutesFixture struct {
	handler     http.Handler
	auth        *authservice.Service
	projects    *projectservice.Service
	permissions *servicepermission.Service
	projectID   string
}

// membershipAccess adapts the project access repository to the permission
// layer's membership port, as the composition root does.
type membershipAccess struct {
	access projectservice.AccessRepository
}

func (m membershipAccess) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.access.Has(ctx, projectservice.ID(projectID), servicepermission.NormalizeEmail(email))
}

// newMembershipRoutesFixture wires the project routes the way production
// does: the auth middleware attaches the actor, and the project service
// authorizes through the real permission service over a file store.
func newMembershipRoutesFixture(t *testing.T) membershipRoutesFixture {
	t.Helper()
	projectStores, err := app.NewProjectRepositories(t.TempDir(), t.TempDir())
	repo := projectStores.Projects
	if err != nil {
		t.Fatal(err)
	}
	access := projectStores.Access
	auth, err := authservice.New(
		context.Background(),
		stores.NewAuthStore(t.TempDir()),
		membershipUserDirectory{
			"admin@example.com":    true,
			"member@example.com":   false,
			"outsider@example.com": false,
		},
		func(string, string, string) authservice.OAuthProvider { return membershipOAuthProvider{} },
		"https://"+membershipBaseHost,
		[]byte("membership-routes-test-key"),
		twoFactorStoreForTest(t),
		sessionRegistryStoreForTest(t),
		testAuthOptions(),
	)
	if err != nil {
		t.Fatalf("New auth service: %v", err)
	}
	permissions := newMembershipPermissions(t, t.TempDir(), auth, access)
	projects := projectservice.New(
		repo, projectservice.ContainerDependencies{}, nil, access,
		projectservice.WithAuthorizer(permissions),
	)
	project, err := projects.Create(
		adminContext(), projectservice.CreateInput{Name: "Members Only"}, "member@example.com",
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	app.NewProjectHandler(projects, app.ProjectHTTP{PublicHostname: membershipBaseHost}).RegisterRoutes(mux)
	return membershipRoutesFixture{
		handler:     httpmiddleware.NewAuth(auth).Wrap(mux),
		auth:        auth,
		projects:    projects,
		permissions: permissions,
		projectID:   string(project.ID),
	}
}

func newMembershipPermissions(
	t *testing.T,
	dataDir string,
	auth *authservice.Service,
	access projectservice.AccessRepository,
) *servicepermission.Service {
	t.Helper()
	store, err := filepermissions.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := servicepermission.NewRegistry(
		servicepermission.ManagementDefinitions(), projectservice.PermissionDefinitions(), servicechat.PermissionDefinitions(), workspaceaccessservice.PermissionDefinitions(), harnessauth.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	service, err := servicepermission.NewService(
		context.Background(), registry, store, auth, membershipAccess{access: access},
	)
	if err != nil {
		t.Fatal(err)
	}
	return service
}

func (f membershipRoutesFixture) do(t *testing.T, email, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if email != "" {
		session, err := f.auth.IssueSession(
			context.Background(), authservice.User{Email: email}, authfeature.SignInMethodPassword, "", "",
		)
		if err != nil {
			t.Fatalf("issue session: %v", err)
		}
		request.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: session})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

// adminContext is a context acting as the administrator.
func adminContext() context.Context {
	return servicepermission.ContextWithActor(
		context.Background(), servicepermission.UserActor("admin@example.com"),
	)
}

// membershipBaseHost is the platform host the membership fixture serves.
const membershipBaseHost = "remote.example.test"

// membershipOAuthProvider is a Google provider no test signs in through.
type membershipOAuthProvider struct{}

// AuthCodeURL returns a fixed consent URL.
func (membershipOAuthProvider) AuthCodeURL(string) string { return "https://accounts.example.test" }

// ExchangeUser returns no user.
func (membershipOAuthProvider) ExchangeUser(context.Context, string) (authservice.User, error) {
	return authservice.User{}, nil
}

// twoFactorStoreForTest and sessionRegistryStoreForTest give the auth service
// the two collaborators it requires. Neither is exercised by these tests.
func twoFactorStoreForTest(t *testing.T) authservice.TwoFactorStore {
	t.Helper()
	_, store, _, err := stores.NewAuthStores(t.TempDir())
	if err != nil {
		t.Fatalf("two-factor store: %v", err)
	}
	return store
}

func sessionRegistryStoreForTest(t *testing.T) authservice.SessionRegistryStore {
	t.Helper()
	_, _, store, err := stores.NewAuthStores(t.TempDir())
	if err != nil {
		t.Fatalf("session registry store: %v", err)
	}
	return store
}

// testAuthOptions are the auth service's tunings, spelled out because New
// rejects a zero TTL or count and a test only needs them to be valid.
func testAuthOptions() authservice.Options {
	return authservice.Options{
		PendingLoginTTL:     5 * time.Minute,
		EnrollmentTTL:       10 * time.Minute,
		RecoveryCodeCount:   10,
		SessionHistoryLimit: 20,
		SetupTokenTTL:       30 * time.Minute,
	}
}
