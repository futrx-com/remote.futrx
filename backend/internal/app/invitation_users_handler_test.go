package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	auth "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
	user "github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	usertransport "github.com/futrx-com/remote.futrx.com/internal/features/user/transport"
)

// usersTestDirectory adapts the real user service to the auth directory port
// so claims and admin checks run against the same persisted users.
type usersTestDirectory struct{ users *userservice.Service }

func (d usersTestDirectory) IsAdmin(ctx context.Context, email string) (bool, error) {
	return d.users.IsAdmin(ctx, email)
}
func (d usersTestDirectory) IsRegistered(ctx context.Context, email string) (bool, error) {
	return d.users.IsRegistered(ctx, email)
}
func (d usersTestDirectory) AddBootstrapAdmin(ctx context.Context, email string) error {
	_, err := d.users.Add(ctx, email, user.RoleAdmin, "")
	return err
}
func (d usersTestDirectory) FirstAdmin(ctx context.Context) (*authservice.UserDirectoryEntry, error) {
	list, err := d.users.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range list {
		if u.Role == user.RoleAdmin {
			return &authservice.UserDirectoryEntry{Email: u.Email}, nil
		}
	}
	return nil, nil
}

// usersTestCleanup is what the real removal cleanup does for invited
// credentials; the auth service is bound once it exists.
type usersTestCleanup struct{ auth *authservice.Service }

func (c *usersTestCleanup) CleanupRemovedUser(ctx context.Context, email string) error {
	if c.auth == nil {
		return nil
	}
	return c.auth.DeleteAccountCredential(ctx, email)
}

type usersFixture struct {
	t     *testing.T
	auth  *authservice.Service
	users *userservice.Service

	oauth *usersTestOAuth
	mux   http.Handler
}

// usersTestOAuth answers the Google callback with whichever user the test set.
type usersTestOAuth struct{ user authservice.User }

func (*usersTestOAuth) AuthCodeURL(string) string { return "https://accounts.example.com" }
func (o *usersTestOAuth) ExchangeUser(context.Context, string) (authservice.User, error) {
	return o.user, nil
}

func newUsersFixture(t *testing.T, google bool) *usersFixture {
	t.Helper()
	root := t.TempDir()
	cleanup := &usersTestCleanup{}
	oauth := &usersTestOAuth{}
	users, err := userservice.Open(root, userservice.WithRemovalCleanup(cleanup))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := authservice.Open(context.Background(), root, usersTestDirectory{users}, func(string, string, string) authservice.OAuthProvider { return oauth }, "https://remote.example.com", authservice.Options{PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 10, SessionHistoryLimit: 20, SetupTokenTTL: 30 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if google {
		if err := svc.ConfigureGoogleOAuth(context.Background(), auth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}); err != nil {
			t.Fatal(err)
		}
	}
	cleanup.auth = svc
	users = users.With(userservice.WithSignIn(svc), userservice.WithInvitations(svc, nil))
	mux := http.NewServeMux()
	usertransport.New(users).RegisterRoutes(mux)
	authtransport.New(svc).RegisterRoutes(mux)
	return &usersFixture{t: t, auth: svc, users: users, oauth: oauth, mux: newAuthMiddleware(svc).Wrap(mux)}
}

// session adds email with role and returns a signed session cookie for it.
func (f *usersFixture) session(email string, role user.Role) *http.Cookie {
	f.t.Helper()
	if _, err := f.users.Add(context.Background(), email, role, ""); err != nil {
		f.t.Fatal(err)
	}
	value, err := f.auth.IssueSession(context.Background(), authservice.User{Email: email, Sub: "google-sub"}, auth.SignInMethodGoogle, "", "")
	if err != nil {
		f.t.Fatal(err)
	}
	return &http.Cookie{Name: auth.SessionCookieName, Value: value}
}

func (f *usersFixture) do(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec
}

func expectUsersStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

func TestUsersHandlerRequiresASession(t *testing.T) {
	f := newUsersFixture(t, true)
	expectUsersStatus(t, f.do(http.MethodGet, "/api/admin/users", "", nil), http.StatusUnauthorized)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"a@example.com","role":"member"}`, nil), http.StatusUnauthorized)
	expectUsersStatus(t, f.do(http.MethodDelete, "/api/admin/users/a@example.com", "", nil), http.StatusUnauthorized)
}

func TestUsersHandlerRejectsNonAdmins(t *testing.T) {
	f := newUsersFixture(t, true)
	member := f.session("member@example.com", user.Role(""))
	expectUsersStatus(t, f.do(http.MethodGet, "/api/admin/users", "", member), http.StatusForbidden)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"a@example.com","role":"member"}`, member), http.StatusForbidden)
	expectUsersStatus(t, f.do(http.MethodDelete, "/api/admin/users/member@example.com", "", member), http.StatusForbidden)
}

func TestUsersHandlerRefusesToAddWithoutGoogle(t *testing.T) {
	f := newUsersFixture(t, false)
	admin := f.session("admin@example.com", user.RoleAdmin)
	rec := f.do(http.MethodPost, "/api/admin/users", `{"email":"new@example.com","role":"member"}`, admin)
	expectUsersStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "configure Google sign-in before adding users") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if got, _ := f.users.Get(context.Background(), "new@example.com"); got != nil {
		t.Fatalf("user was created despite refusal: %+v", got)
	}
}

func TestUsersHandlerAddsAndRejectsDuplicates(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)

	rec := f.do(http.MethodPost, "/api/admin/users", `{"email":" New@Example.com ","role":"member"}`, admin)
	expectUsersStatus(t, rec, http.StatusCreated)
	got := decodeJSON[user.User](t, rec)
	if got.Email != "new@example.com" || got.Role != user.Role("") || got.AddedBy != "admin@example.com" {
		t.Fatalf("created = %+v", got)
	}

	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"new@example.com","role":"admin"}`, admin), http.StatusConflict)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"x@example.com","role":"owner"}`, admin), http.StatusBadRequest)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{`, admin), http.StatusBadRequest)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"nope","role":"member"}`, admin), http.StatusBadRequest)
}

func TestUsersHandlerChangesRoles(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"new@example.com","role":"member"}`, admin), http.StatusCreated)

	rec := f.do(http.MethodPut, "/api/admin/users/new@example.com/role", `{"role":"admin"}`, admin)
	expectUsersStatus(t, rec, http.StatusOK)
	if got := decodeJSON[user.User](t, rec); got.Role != user.RoleAdmin {
		t.Fatalf("role = %q", got.Role)
	}
	expectUsersStatus(t, f.do(http.MethodPut, "/api/admin/users/missing@example.com/role", `{"role":"admin"}`, admin), http.StatusNotFound)
	expectUsersStatus(t, f.do(http.MethodPut, "/api/admin/users/new@example.com/role", `{"role":"owner"}`, admin), http.StatusBadRequest)
	expectUsersStatus(t, f.do(http.MethodGet, "/api/admin/users/new@example.com/role", "", admin), http.StatusMethodNotAllowed)
}

func TestUsersHandlerListsAndRemoves(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	expectUsersStatus(t, f.do(http.MethodPost, "/api/admin/users", `{"email":"new@example.com","role":"member"}`, admin), http.StatusCreated)

	rec := f.do(http.MethodGet, "/api/admin/users", "", admin)
	expectUsersStatus(t, rec, http.StatusOK)
	if got := decodeJSON[[]user.User](t, rec); len(got) != 2 {
		t.Fatalf("list = %+v", got)
	}
	expectUsersStatus(t, f.do(http.MethodDelete, "/api/admin/users/new@example.com", "", admin), http.StatusOK)
	expectUsersStatus(t, f.do(http.MethodDelete, "/api/admin/users/new@example.com", "", admin), http.StatusNotFound)
}

func TestUsersHandlerProtectsTheLastAdmin(t *testing.T) {
	f := newUsersFixture(t, true)
	admin := f.session("admin@example.com", user.RoleAdmin)
	expectUsersStatus(t, f.do(http.MethodPut, "/api/admin/users/admin@example.com/role", `{"role":"member"}`, admin), http.StatusConflict)
	expectUsersStatus(t, f.do(http.MethodDelete, "/api/admin/users/admin@example.com", "", admin), http.StatusConflict)
}

func TestUsersHandlerProtectsTheLocalAdministrator(t *testing.T) {
	f := newUsersFixture(t, true)
	const localEmail = "owner@example.com"
	const localPassword = "local admin password"
	if _, err := f.auth.ClaimLocalAdmin(context.Background(), authservice.ClaimRequest{Email: localEmail, Password: localPassword, SetupToken: setupTokenFor(t, f.auth)}); err != nil {
		t.Fatal(err)
	}
	// A second administrator makes the last-admin rule irrelevant, so the
	// refusals below can only come from the local-admin guard.
	other := f.session("other@example.com", user.RoleAdmin)

	rec := f.do(http.MethodPut, "/api/admin/users/owner@example.com/role", `{"role":"member"}`, other)
	expectUsersStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "the local administrator cannot be demoted") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	rec = f.do(http.MethodDelete, "/api/admin/users/owner@example.com", "", other)
	expectUsersStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "the local administrator cannot be removed") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	// Keeping the local administrator an admin is allowed.
	expectUsersStatus(t, f.do(http.MethodPut, "/api/admin/users/owner@example.com/role", `{"role":"admin"}`, other), http.StatusOK)
}

func setupTokenFor(t *testing.T, svc *authservice.Service) string {
	t.Helper()
	token, err := svc.EnsureSetupToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return token
}
func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}
