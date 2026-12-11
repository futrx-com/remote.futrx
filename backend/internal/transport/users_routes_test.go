package transport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	usertransport "github.com/futrx-com/remote.futrx.com/internal/features/user/transport"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filesessions"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filetwofactor"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// usersAuditLog records the user directory's audit entries.
type usersAuditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

// Record keeps entry.
func (l *usersAuditLog) Record(_ context.Context, entry coreaudit.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

// usersRemovalCleanup records whose identity-keyed resources were revoked.
type usersRemovalCleanup struct {
	emails []string
}

// CleanupRemovedUser records email.
func (c *usersRemovalCleanup) CleanupRemovedUser(_ context.Context, email string) error {
	c.emails = append(c.emails, email)
	return nil
}

// The admin users routes, driven through the real auth service and
// middleware into the user directory and its file store. This pins every
// status, body, audit entry, and stored record the routes produce.
func TestAdminUsersRoutes(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()

	usersStore, err := userstorage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, seeded := range []userservice.User{
		{Email: "owner@example.com", Role: user.RoleAdmin, AddedAt: 1},
		{Email: "member@example.com", AddedAt: 2, AddedBy: "owner@example.com"},
	} {
		if err := usersStore.Add(ctx, seeded); err != nil {
			t.Fatal(err)
		}
	}
	authStore := fileauth.New(t.TempDir())
	if err := authStore.CreateLocalAdmin(ctx, serviceauth.LocalAdminCredential{
		Email: "local@example.com", PasswordHash: "unused",
	}); err != nil {
		t.Fatal(err)
	}
	twoFactor, err := filetwofactor.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := filesessions.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.NewAuth(
		ctx, authStore, userservice.New(usersStore), "https://remote.example.com", twoFactor, sessions,
		service.AuthOptions{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 10,
			SessionHistoryLimit: 20, SetupTokenTTL: 30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	auditLog := &usersAuditLog{}
	cleanup := &usersRemovalCleanup{}
	mux := http.NewServeMux()
	users := userservice.New(usersStore, userservice.WithAudit(auditLog), userservice.WithSignIn(auth), userservice.WithRemovalCleanup(cleanup))
	usertransport.New(users).RegisterRoutes(mux)
	server := httpmiddleware.NewAuth(auth).Wrap(mux)

	signIn := func(user serviceauth.User, method serviceauth.SignInMethod) string {
		t.Helper()
		cookie, err := auth.IssueSession(ctx, user, method, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return cookie
	}
	owner := signIn(serviceauth.User{Email: "Owner@Example.com"}, serviceauth.SignInMethodGoogle)
	member := signIn(serviceauth.User{Email: "member@example.com"}, serviceauth.SignInMethodGoogle)
	local := signIn(serviceauth.User{Email: "local@example.com", Sub: "local-admin"}, serviceauth.SignInMethodPassword)

	send := func(cookie, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: serviceauth.SessionCookieName, Value: cookie})
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		return recorder
	}
	expect := func(cookie, method, path, body string, status int, want string) {
		t.Helper()
		got := send(cookie, method, path, body)
		if got.Code != status || got.Body.String() != want {
			t.Fatalf("%s %s %s = %d %q, want %d %q", method, path, body, got.Code, got.Body, status, want)
		}
	}
	expectError := func(cookie, method, path, body string, status int, message string) {
		t.Helper()
		expect(cookie, method, path, body, status, `{"error":"`+message+`"}`+"\n")
	}
	expectUser := func(cookie, method, path, body string, status int, want userservice.User) {
		t.Helper()
		got := send(cookie, method, path, body)
		var decoded userservice.User
		if err := json.Unmarshal(got.Body.Bytes(), &decoded); err != nil || got.Code != status {
			t.Fatalf("%s %s %s = %d %s, want %d", method, path, body, got.Code, got.Body, status)
		}
		if want.AddedAt == -1 {
			if decoded.AddedAt < time.Now().Add(-time.Minute).UnixMilli() {
				t.Fatalf("%s %s: addedAt = %d, want now", method, path, decoded.AddedAt)
			}
			want.AddedAt = decoded.AddedAt
		}
		if decoded != want {
			t.Fatalf("%s %s %s = %+v, want %+v", method, path, body, decoded, want)
		}
	}

	// Without a session the middleware refuses before the routes run.
	expect("", http.MethodGet, "/api/admin/users", "", http.StatusUnauthorized, "authentication required\n")

	// A member is refused on every route before anything else is checked.
	expectError(member, http.MethodGet, "/api/admin/users", "", http.StatusForbidden, "admin only")
	expectError(member, http.MethodPost, "/api/admin/users", "{", http.StatusForbidden, "admin only")
	expectError(member, http.MethodPatch, "/api/admin/users", "", http.StatusForbidden, "admin only")
	expectError(member, http.MethodGet, "/api/admin/users/", "", http.StatusForbidden, "admin only")
	expectError(member, http.MethodPut, "/api/admin/users/member%40example.com/role", "{", http.StatusForbidden, "admin only")
	expectError(member, http.MethodDelete, "/api/admin/users/owner%40example.com", "", http.StatusForbidden, "admin only")

	// An administrator lists the directory, sorted by email.
	expect(owner, http.MethodGet, "/api/admin/users", "", http.StatusOK,
		`[{"email":"member@example.com","role":"","addedAt":2,"addedBy":"owner@example.com"},`+
			`{"email":"owner@example.com","role":"admin","addedAt":1}]`+"\n")
	expectError(owner, http.MethodPatch, "/api/admin/users", "", http.StatusMethodNotAllowed, "method not allowed")

	// Nobody is invited until Google sign-in is configured, whatever the body.
	expectError(owner, http.MethodPost, "/api/admin/users", "{", http.StatusConflict, "configure Google sign-in before adding users")
	if err := auth.ConfigureGoogleOAuth(ctx, serviceauth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}); err != nil {
		t.Fatal(err)
	}
	expectError(owner, http.MethodPost, "/api/admin/users", "{", http.StatusBadRequest, "invalid json")
	expectError(owner, http.MethodPost, "/api/admin/users", `{"email":"new@example.com","role":"owner"}`, http.StatusBadRequest, "role must be 'admin' or empty")
	expectError(owner, http.MethodPost, "/api/admin/users", `{"email":"not-an-email"}`, http.StatusBadRequest, "invalid email")
	expectUser(owner, http.MethodPost, "/api/admin/users", `{"email":" New@Example.com ","role":"member"}`, http.StatusCreated,
		userservice.User{Email: "new@example.com", AddedAt: -1, AddedBy: "owner@example.com"})
	expectError(owner, http.MethodPost, "/api/admin/users", `{"email":"new@example.com"}`, http.StatusConflict, "user already exists")

	// A user's resource path must name a valid, escaped email.
	expectError(owner, http.MethodGet, "/api/admin/users/", "", http.StatusBadRequest, "missing email")
	expectError(owner, http.MethodDelete, "/api/admin/users/bad%25zz", "", http.StatusBadRequest, "invalid email path")
	expectError(owner, http.MethodGet, "/api/admin/users/new%40example.com", "", http.StatusMethodNotAllowed, "method not allowed")

	// Role changes.
	expectError(owner, http.MethodGet, "/api/admin/users/new%40example.com/role", "", http.StatusMethodNotAllowed, "method not allowed")
	expectError(owner, http.MethodPut, "/api/admin/users/new%40example.com/role", "{", http.StatusBadRequest, "invalid json")
	expectError(owner, http.MethodPut, "/api/admin/users/new%40example.com/role", `{"role":"owner"}`, http.StatusBadRequest, "role must be 'admin' or empty")
	expectError(owner, http.MethodPut, "/api/admin/users/Local%40Example.com/role", `{"role":""}`, http.StatusConflict, "the local administrator cannot be demoted")
	expectError(owner, http.MethodPut, "/api/admin/users/ghost%40example.com/role", `{"role":"admin"}`, http.StatusNotFound, "user not found")
	expectError(owner, http.MethodPut, "/api/admin/users/not-an-email/role", `{"role":"admin"}`, http.StatusBadRequest, "invalid email")
	expectUser(owner, http.MethodPut, "/api/admin/users/New%40example.com/role", `{"role":"admin"}`, http.StatusOK,
		userservice.User{Email: "new@example.com", Role: user.RoleAdmin, AddedAt: -1, AddedBy: "owner@example.com"})
	expectUser(owner, http.MethodPut, "/api/admin/users/new%40example.com/role", `{"role":"member"}`, http.StatusOK,
		userservice.User{Email: "new@example.com", AddedAt: -1, AddedBy: "owner@example.com"})

	// The local administrator is an administrator without a directory entry,
	// and the directory keeps its own last administrator.
	expectError(local, http.MethodPut, "/api/admin/users/owner%40example.com/role", `{"role":""}`, http.StatusConflict, "cannot demote the last admin")
	expectError(local, http.MethodDelete, "/api/admin/users/owner%40example.com", "", http.StatusConflict, "cannot remove the last admin")

	// Removal.
	expectError(owner, http.MethodDelete, "/api/admin/users/local%40example.com", "", http.StatusConflict, "the local administrator cannot be removed")
	expectError(owner, http.MethodDelete, "/api/admin/users/ghost%40example.com", "", http.StatusNotFound, "user not found")
	expect(owner, http.MethodDelete, "/api/admin/users/new%40example.com/anything", "", http.StatusOK, `{"ok":true}`+"\n")
	expect(owner, http.MethodDelete, "/api/admin/users/Member%40Example.com", "", http.StatusOK, `{"ok":true}`+"\n")
	if want := []string{"new@example.com", "member@example.com"}; !reflect.DeepEqual(cleanup.emails, want) {
		t.Fatalf("revoked = %v, want %v", cleanup.emails, want)
	}

	// Only operations that reached the directory are audited.
	type auditSummary struct {
		Action string
		Target string
		Meta   coreaudit.Meta
		Error  string
	}
	var audited []auditSummary
	for _, entry := range auditLog.entries {
		if entry.Target.Type != coreaudit.TargetUser || entry.Target.Name != entry.Target.ID || entry.OK != (entry.Error == "") {
			t.Fatalf("audit entry = %+v", entry)
		}
		audited = append(audited, auditSummary{entry.Action, entry.Target.ID, entry.Meta, entry.Error})
	}
	invited := coreaudit.Meta{"role": "", "addedBy": "owner@example.com"}
	want := []auditSummary{
		{coreaudit.ActionUserInvite, "not-an-email", invited, "invalid email"},
		{coreaudit.ActionUserInvite, "new@example.com", invited, ""},
		{coreaudit.ActionUserInvite, "new@example.com", invited, "user already exists"},
		{coreaudit.ActionUserRoleChange, "ghost@example.com", coreaudit.Meta{"role": "admin"}, "user not found"},
		{coreaudit.ActionUserRoleChange, "not-an-email", coreaudit.Meta{"role": "admin"}, "invalid email"},
		{coreaudit.ActionUserRoleChange, "new@example.com", coreaudit.Meta{"role": "admin"}, ""},
		{coreaudit.ActionUserRoleChange, "new@example.com", coreaudit.Meta{"role": ""}, ""},
		{coreaudit.ActionUserRoleChange, "owner@example.com", coreaudit.Meta{"role": ""}, "cannot demote the last admin"},
		{coreaudit.ActionUserRemove, "owner@example.com", nil, "cannot remove the last admin"},
		{coreaudit.ActionUserRemove, "ghost@example.com", nil, "user not found"},
		{coreaudit.ActionUserRemove, "new@example.com", nil, ""},
		{coreaudit.ActionUserRemove, "member@example.com", nil, ""},
	}
	if !reflect.DeepEqual(audited, want) {
		t.Fatalf("audit =\n%+v\nwant\n%+v", audited, want)
	}

	// The directory file holds what is left.
	data, err := os.ReadFile(filepath.Join(dataDir, "users.json"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"users\": [\n    {\n      \"email\": \"owner@example.com\",\n      \"role\": \"admin\",\n      \"addedAt\": 1\n    }\n  ]\n}\n"; string(data) != want {
		t.Fatalf("users.json = %q, want %q", data, want)
	}
}
