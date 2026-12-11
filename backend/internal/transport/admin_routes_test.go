package transport

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	accesshandler "github.com/futrx-com/remote.futrx.com/internal/core/access/handler"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authstorage "github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	httphandlers "github.com/futrx-com/remote.futrx.com/internal/transport/http/handlers"
	httpmiddleware "github.com/futrx-com/remote.futrx.com/internal/transport/http/middleware"
)

// adminGoldenFile is the recorded response of every audit and permissions
// administration route. Regenerate it with UPDATE_ADMIN_GOLDEN=1 only when a
// behavior change is intended.
const adminGoldenFile = "testdata/admin_routes.golden.json"

// adminStep is one recorded request and its response.
type adminStep struct {
	Name               string `json:"name"`
	Method             string `json:"method"`
	Path               string `json:"path"`
	Status             int    `json:"status"`
	ContentType        string `json:"contentType,omitempty"`
	ContentDisposition string `json:"contentDisposition,omitempty"`
	NoSniff            string `json:"noSniff,omitempty"`
	Body               string `json:"body"`
}

// adminMembership answers project membership from the project access store,
// as the wiring does.
type adminMembership struct {
	access projectservice.AccessRepository
}

// HasAccess reports whether email is a member of projectID.
func (m adminMembership) HasAccess(ctx context.Context, projectID, email string) (bool, error) {
	return m.access.Has(ctx, projectservice.ID(projectID), coreaccess.NormalizeEmail(email))
}

// TestAdminRoutesMatchTheGolden pins the audit log and permission policy
// administration routes behind the real auth middleware, over the real file
// stores, with the clocks and IDs fixed so every response is reproducible.
func TestAdminRoutesMatchTheGolden(t *testing.T) {
	ctx := context.Background()
	fixed := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)

	usersStore, err := userstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, seeded := range []userservice.User{
		{Email: "owner@example.com", Role: user.RoleAdmin, AddedAt: 1},
		{Email: "member@example.com", AddedAt: 2, AddedBy: "owner@example.com"},
		{Email: "reviewer@example.com", AddedAt: 3, AddedBy: "owner@example.com"},
	} {
		if err := usersStore.Add(ctx, seeded); err != nil {
			t.Fatal(err)
		}
	}
	twoFactor, err := authstorage.NewTwoFactorStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := authstorage.NewSessionStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.NewAuth(
		ctx, authstorage.New(t.TempDir()), userservice.New(usersStore), "https://remote.example.com", twoFactor, sessions,
		service.AuthOptions{
			PendingLoginTTL: 5 * time.Minute, EnrollmentTTL: 10 * time.Minute, RecoveryCodeCount: 10,
			SessionHistoryLimit: 20, SetupTokenTTL: 30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	// The audit log, over its file store, holds entries across two months.
	auditStore, err := coreaudit.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auditLog := coreaudit.New(auditStore, coreaudit.WithClock(func() time.Time { return fixed }))
	for _, entry := range []coreaudit.Entry{
		{At: time.Date(2026, 10, 2, 8, 0, 0, 0, time.UTC), Actor: coreaudit.Actor{Email: "Owner@Example.com", IsAdmin: true}, Action: coreaudit.ActionUserInvite,
			Target: coreaudit.Target{Type: coreaudit.TargetUser, ID: "member@example.com", Name: "member@example.com"}, Meta: coreaudit.Meta{"role": ""}, OK: true, IP: "203.0.113.5", UserAgent: "browser/1"},
		{At: time.Date(2026, 10, 9, 12, 15, 0, 0, time.UTC), Actor: coreaudit.Actor{Email: "member@example.com"}, Action: coreaudit.ActionProjectCreate,
			Target: coreaudit.Target{Type: coreaudit.TargetProject, ID: "aaaa1111", Name: "Alpha"}, Meta: coreaudit.Meta{"slug": "alpha"}, OK: true},
		{At: time.Date(2026, 10, 30, 23, 59, 0, 0, time.UTC), Actor: coreaudit.Actor{Email: "member@example.com"}, Action: coreaudit.ActionProjectCreate,
			Target: coreaudit.Target{Type: coreaudit.TargetProject, ID: "bbbb2222", Name: "Beta"}, OK: false, Error: "name taken"},
		{At: time.Date(2026, 11, 3, 7, 45, 0, 0, time.UTC), Actor: coreaudit.Actor{Email: "owner@example.com", IsAdmin: true}, Action: coreaudit.ActionProjectMemberRemove,
			Target: coreaudit.Target{Type: coreaudit.TargetProject, ID: "aaaa1111", Name: "Alpha"}, Meta: coreaudit.Meta{"member": "reviewer@example.com"}, OK: true},
		{At: time.Date(2026, 11, 20, 16, 0, 0, 0, time.UTC), Actor: coreaudit.Actor{Email: "reviewer@example.com"}, Action: coreaudit.ActionUserRoleChange,
			Target: coreaudit.Target{Type: coreaudit.TargetUser, ID: "reviewer@example.com", Name: "reviewer@example.com"}, Meta: coreaudit.Meta{"role": "admin"}, OK: false, Error: "admin only"},
		{Actor: coreaudit.Actor{Email: "owner@example.com", IsAdmin: true}, Action: coreaudit.ActionUserRemove,
			Target: coreaudit.Target{Type: coreaudit.TargetUser, ID: "ghost@example.com", Name: "ghost@example.com"}, OK: false, Error: "user not found"},
	} {
		auditLog.Record(ctx, entry)
	}

	// The permission policy, over its file store, with the built-in roles.
	access, err := projectstorage.NewAccessStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := access.Add(ctx, "aaaa1111", "member@example.com"); err != nil {
		t.Fatal(err)
	}
	policy, err := coreaccess.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(), projectservice.PermissionDefinitions(), workspaceaccessservice.PermissionDefinitions(),
		servicechat.PermissionDefinitions(), harnessauth.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	ids := 0
	permissions, err := coreaccess.NewService(ctx, registry, policy, auth, adminMembership{access: access},
		coreaccess.WithClock(func() time.Time { return fixed }),
		coreaccess.WithIDGenerator(func() (string, error) { ids++; return fmt.Sprintf("id-%03d", ids), nil }),
		coreaccess.WithBuiltinAdminRole(),
		coreaccess.WithBuiltinMemberRole(harnessauth.PermissionAccountUse),
	)
	if err != nil {
		t.Fatal(err)
	}

	// The routes as the wiring mounts them behind the auth middleware, and
	// as a server without authentication mounts them.
	mux := http.NewServeMux()
	coreaudit.NewHandler(auditLog, coreaudit.HandlerConfig{}).RegisterRoutes(mux)
	accesshandler.New(permissions).RegisterRoutes(mux)
	httphandlers.NewPermissionAccountsHandler(nil).RegisterRoutes(mux)
	server := httpmiddleware.NewAuth(auth).Wrap(mux)
	open := http.NewServeMux()
	coreaudit.NewHandler(auditLog, coreaudit.HandlerConfig{AuthenticationDisabled: true}).RegisterRoutes(open)
	accesshandler.New(permissions).RegisterRoutes(open)
	httphandlers.NewPermissionAccountsHandler(nil).RegisterRoutes(open)
	unavailableMux := http.NewServeMux()
	coreaudit.NewHandler(nil, coreaudit.HandlerConfig{}).RegisterRoutes(unavailableMux)
	unavailable := httpmiddleware.NewAuth(auth).Wrap(unavailableMux)
	storelessMux := http.NewServeMux()
	coreaudit.NewHandler(coreaudit.New(nil), coreaudit.HandlerConfig{}).RegisterRoutes(storelessMux)
	storeless := httpmiddleware.NewAuth(auth).Wrap(storelessMux)

	signIn := func(email string) string {
		t.Helper()
		cookie, err := auth.IssueSession(ctx, authservice.User{Email: email}, authfeature.SignInMethodGoogle, "", "")
		if err != nil {
			t.Fatal(err)
		}
		return cookie
	}
	owner, member, outsider := signIn("owner@example.com"), signIn("member@example.com"), signIn("outsider@example.com")

	var steps []adminStep
	var last *httptest.ResponseRecorder
	send := func(name string, handler http.Handler, cookie, method, path, body string) {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: authfeature.SessionCookieName, Value: cookie})
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		last = recorder
		steps = append(steps, adminStep{
			Name:               name,
			Method:             method,
			Path:               path,
			Status:             recorder.Code,
			ContentType:        recorder.Header().Get("Content-Type"),
			ContentDisposition: recorder.Header().Get("Content-Disposition"),
			NoSniff:            recorder.Header().Get("X-Content-Type-Options"),
			Body:               recorder.Body.String(),
		})
	}
	nextCursor := func() string {
		t.Helper()
		var page struct {
			NextCursor string `json:"nextCursor"`
		}
		if err := json.Unmarshal(last.Body.Bytes(), &page); err != nil || page.NextCursor == "" {
			t.Fatalf("no next cursor in %s: %v", last.Body, err)
		}
		return page.NextCursor
	}

	// The audit log.
	const auditPath, exportPath = "/api/admin/audit", "/api/admin/audit/export"
	send("audit anonymous", server, "", http.MethodGet, auditPath, "")
	send("audit unregistered", server, outsider, http.MethodGet, auditPath, "")
	send("audit member", server, member, http.MethodGet, auditPath, "")
	send("audit wrong method", server, owner, http.MethodPost, auditPath, "")
	send("audit all", server, owner, http.MethodGet, auditPath, "")
	send("audit first page", server, owner, http.MethodGet, auditPath+"?limit=2", "")
	send("audit second page", server, owner, http.MethodGet, auditPath+"?limit=2&cursor="+nextCursor(), "")
	send("audit third page", server, owner, http.MethodGet, auditPath+"?limit=2&cursor="+nextCursor(), "")
	send("audit action prefix", server, owner, http.MethodGet, auditPath+"?action=project.", "")
	send("audit actor", server, owner, http.MethodGet, auditPath+"?actor=+MEMBER@example.com+", "")
	send("audit project", server, owner, http.MethodGet, auditPath+"?project=aaaa1111", "")
	send("audit target", server, owner, http.MethodGet, auditPath+"?target=reviewer@example.com", "")
	send("audit from rfc3339", server, owner, http.MethodGet, auditPath+"?from=2026-11-01T00:00:00Z", "")
	send("audit to unix millis", server, owner, http.MethodGet,
		auditPath+fmt.Sprintf("?to=%d", time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC).UnixMilli()), "")
	send("audit from offset", server, owner, http.MethodGet, auditPath+"?from=2026-11-20T18:00:00%2B02:00", "")
	send("audit bad from", server, owner, http.MethodGet, auditPath+"?from=yesterday", "")
	send("audit bad to", server, owner, http.MethodGet, auditPath+"?to=soon", "")
	send("audit bad cursor", server, owner, http.MethodGet, auditPath+"?cursor=bogus", "")
	send("audit bad limit", server, owner, http.MethodGet, auditPath+"?limit=lots", "")
	send("audit huge limit", server, owner, http.MethodGet, auditPath+"?limit=100000", "")
	send("export member", server, member, http.MethodGet, exportPath, "")
	send("export wrong method", server, owner, http.MethodPost, exportPath, "")
	send("export all", server, owner, http.MethodGet, exportPath, "")
	send("export filtered", server, owner, http.MethodGet, exportPath+"?action=project.&from=2026-10-05T00:00:00Z&to=2026-11-04T00:00:00Z", "")
	send("export project", server, owner, http.MethodGet, exportPath+"?project=aaaa1111", "")
	send("export bad from", server, owner, http.MethodGet, exportPath+"?from=nope", "")
	send("export bad to", server, owner, http.MethodGet, exportPath+"?to=nope", "")
	send("audit without authentication", open, "", http.MethodGet, auditPath+"?limit=1", "")
	send("export without authentication", open, "", http.MethodGet, exportPath+"?target=ghost@example.com", "")
	send("audit unavailable", unavailable, owner, http.MethodGet, auditPath, "")
	send("export unavailable", unavailable, owner, http.MethodGet, exportPath, "")
	send("audit without a store", storeless, owner, http.MethodGet, auditPath, "")
	send("export without a store", storeless, owner, http.MethodGet, exportPath, "")
	send("audit without a store member", storeless, member, http.MethodGet, auditPath, "")

	// The permission policy.
	const base = "/api/admin/permissions"
	send("definitions anonymous", server, "", http.MethodGet, base+"/definitions", "")
	send("definitions member", server, member, http.MethodGet, base+"/definitions", "")
	send("definitions", server, owner, http.MethodGet, base+"/definitions", "")
	send("definitions wrong method", server, owner, http.MethodPost, base+"/definitions", "")
	send("roles", server, owner, http.MethodGet, base+"/roles", "")
	send("roles member", server, member, http.MethodGet, base+"/roles", "")
	send("roles wrong method", server, owner, http.MethodDelete, base+"/roles", "")
	send("create role bad json", server, owner, http.MethodPost, base+"/roles", "{")
	send("create role unnamed", server, owner, http.MethodPost, base+"/roles", `{"name":"","rules":[]}`)
	send("create role unknown permission", server, owner, http.MethodPost, base+"/roles", `{"name":"Odd","rules":[{"permission":"nope.nothing","effect":"allow"}]}`)
	send("create role bad effect", server, owner, http.MethodPost, base+"/roles", `{"name":"Odd","rules":[{"permission":"projects.lifecycle.manage","effect":"maybe"}]}`)
	send("create role member", server, member, http.MethodPost, base+"/roles", `{"name":"Mine","rules":[]}`)
	send("create role", server, owner, http.MethodPost, base+"/roles",
		`{"name":"Reviewers","description":"Read-only review","rules":[{"permission":"projects.lifecycle.manage","effect":"allow"},{"permission":"workspace.terminal.use","effect":"deny"}]}`)
	var role struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(last.Body.Bytes(), &role); err != nil || role.ID == "" {
		t.Fatalf("created role = %s: %v", last.Body, err)
	}
	rolePath := base + "/roles/" + role.ID
	send("update role", server, owner, http.MethodPut, rolePath, `{"name":"Reviewers","description":"Reviews","rules":[{"permission":"projects.lifecycle.manage","effect":"allow"}]}`)
	send("update role bad json", server, owner, http.MethodPut, rolePath, "{")
	send("update missing role", server, owner, http.MethodPut, base+"/roles/missing", `{"name":"X","rules":[]}`)
	send("role without id", server, owner, http.MethodPut, base+"/roles/", `{"name":"X","rules":[]}`)
	send("role nested path", server, owner, http.MethodPut, base+"/roles/a/b", `{"name":"X","rules":[]}`)
	send("role wrong method", server, owner, http.MethodGet, rolePath, "")
	send("bindings empty", server, owner, http.MethodGet, base+"/bindings", "")
	send("bind bad json", server, owner, http.MethodPost, base+"/bindings", "{")
	send("bind unregistered", server, owner, http.MethodPost, base+"/bindings", `{"userEmail":"ghost@example.com","roleId":"`+role.ID+`","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("bind bad scope", server, owner, http.MethodPost, base+"/bindings", `{"userEmail":"member@example.com","roleId":"`+role.ID+`","scope":{"kind":"galaxy"}}`)
	send("bind", server, owner, http.MethodPost, base+"/bindings", `{"userEmail":"member@example.com","roleId":"`+role.ID+`","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("bindings", server, owner, http.MethodGet, base+"/bindings", "")
	send("delete bound role", server, owner, http.MethodDelete, rolePath, "")
	send("unbind missing params", server, owner, http.MethodDelete, base+"/bindings?userEmail=member@example.com", "")
	send("unbind", server, owner, http.MethodDelete, base+"/bindings?userEmail=member@example.com&roleId="+role.ID+"&scopeKind=project&scopeId=aaaa1111", "")
	send("bindings wrong method", server, owner, http.MethodPut, base+"/bindings", "")
	send("bind again", server, owner, http.MethodPost, base+"/bindings", `{"userEmail":"member@example.com","roleId":"`+role.ID+`","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("delete bound role with unbind", server, owner, http.MethodDelete, rolePath+"?unbind=true", "")
	send("delete missing role", server, owner, http.MethodDelete, base+"/roles/missing", "")
	send("assignments empty", server, owner, http.MethodGet, base+"/assignments", "")
	send("assign bad json", server, owner, http.MethodPost, base+"/assignments", "{")
	send("assign bad effect", server, owner, http.MethodPost, base+"/assignments", `{"userEmail":"member@example.com","permission":"projects.lifecycle.manage","effect":"perhaps","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("assign unknown permission", server, owner, http.MethodPost, base+"/assignments", `{"userEmail":"member@example.com","permission":"nope.nothing","effect":"deny","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("assign unregistered", server, owner, http.MethodPost, base+"/assignments", `{"userEmail":"ghost@example.com","permission":"projects.lifecycle.manage","effect":"deny","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("assign member", server, member, http.MethodPost, base+"/assignments", `{"userEmail":"member@example.com","permission":"projects.lifecycle.manage","effect":"allow","scope":{"kind":"platform"}}`)
	send("assign", server, owner, http.MethodPost, base+"/assignments", `{"userEmail":"member@example.com","permission":"projects.lifecycle.manage","effect":"deny","scope":{"kind":"project","id":"aaaa1111"}}`)
	send("assignments", server, owner, http.MethodGet, base+"/assignments", "")
	send("effective member platform", server, member, http.MethodGet, base+"/effective", "")
	send("effective member project", server, member, http.MethodGet, base+"/effective?projectId=aaaa1111", "")
	send("effective owner project", server, owner, http.MethodGet, base+"/effective?projectId=aaaa1111", "")
	send("effective wrong method", server, owner, http.MethodPost, base+"/effective", "")
	send("unassign missing params", server, owner, http.MethodDelete, base+"/assignments?userEmail=member@example.com&permission=projects.lifecycle.manage", "")
	send("unassign", server, owner, http.MethodDelete, base+"/assignments?userEmail=member@example.com&permission=projects.lifecycle.manage&scopeKind=project&scopeId=aaaa1111", "")
	send("assignments after unassign", server, owner, http.MethodGet, base+"/assignments", "")
	send("assignments wrong method", server, owner, http.MethodPatch, base+"/assignments", "")
	send("roles after changes", server, owner, http.MethodGet, base+"/roles", "")
	send("accounts unavailable", server, owner, http.MethodGet, base+"/accounts", "")
	send("accounts wrong method", server, owner, http.MethodPost, base+"/accounts", "")
	send("definitions without authentication", open, "", http.MethodGet, base+"/definitions", "")
	send("effective without authentication", open, "", http.MethodGet, base+"/effective", "")

	got, err := json.MarshalIndent(steps, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_ADMIN_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(adminGoldenFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(adminGoldenFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(adminGoldenFile)
	if err != nil {
		t.Fatalf("read %s (run with UPDATE_ADMIN_GOLDEN=1 to record it): %v", adminGoldenFile, err)
	}
	if string(got) != string(want) {
		gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("admin routes differ from %s at line %d:\n got: %s\nwant: %s", adminGoldenFile, i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("admin routes differ from %s in length: got %d lines, want %d", adminGoldenFile, len(gotLines), len(wantLines))
	}
}
