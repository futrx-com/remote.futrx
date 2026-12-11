package tests

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess/transport"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// TestWorkspacePreviewEnforcesCurrentPolicyAndRevocation checks each
// workspace tool port against the live policy: members and administrators
// pass, outsiders and anonymous callers do not, a share link never opens a
// tool, and a deny assignment takes effect on the member's existing session.
func TestWorkspacePreviewEnforcesCurrentPolicyAndRevocation(t *testing.T) {
	for _, tc := range []struct {
		port int
		key  coreaccess.Key
	}{{8842, workspaceaccess.IDEPermission}, {8843, "workspace.terminal.use"}, {8844, "workspace.files.use"}, {9222, "workspace.browser.use"}} {
		t.Run(fmt.Sprint(tc.port), func(t *testing.T) {
			users := userDirectory{
				"admin@example.com":    true,
				"member@example.com":   false,
				"outsider@example.com": false,
			}
			authSvc := newAuth(t, users)
			projects := projectDirectory{members: map[string]bool{"member@example.com": true}}
			permissions := newPermissions(t, authSvc, projects)
			shares := &shareAuthorizerStub{validToken: "shared", allows: true}
			mux := verifyMux(service.New(authSvc, projects,
				service.WithWorkspaceAccess(workspaceaccessservice.New(permissions)), service.WithShares(shares)))
			cookie := func(email string) *http.Cookie {
				value, err := authSvc.IssueSession(context.Background(), authservice.User{Email: email}, auth.SignInMethodPassword, "", "")
				if err != nil {
					t.Fatal(err)
				}
				return &http.Cookie{Name: auth.SessionCookieName, Value: value}
			}
			member, admin, outsider := cookie("member@example.com"), cookie("admin@example.com"), cookie("outsider@example.com")
			routes := []struct{ host, uri string }{
				{verifyProjectSlug + fmt.Sprint("--", tc.port, ".dev.") + verifyBaseHost, "/?share=shared"},
			}
			for _, route := range routes {
				for _, test := range []struct {
					cookie *http.Cookie
					status int
				}{{nil, 302}, {member, 200}, {admin, 200}, {outsider, 403}} {
					r := verifyRequest(t, mux, route.host, route.uri, test.cookie)
					if r.Code != test.status {
						t.Fatalf("%s%s: %d want %d: %s", route.host, route.uri, r.Code, test.status, r.Body)
					}
				}
			}
			if _, err := permissions.SetAssignment(adminContext(), coreaccess.AssignmentInput{UserEmail: "member@example.com", Permission: tc.key, Effect: coreaccess.Deny, Scope: coreaccess.ProjectScope(projectID)}); err != nil {
				t.Fatal(err)
			}
			// Reuse the same session; revocation does not depend on signing in again.
			for _, route := range routes {
				if r := verifyRequest(t, mux, route.host, route.uri, member); r.Code != 403 {
					t.Fatalf("revoked %s%s: %d %s", route.host, route.uri, r.Code, r.Body)
				}
				if r := verifyRequest(t, mux, route.host, route.uri, admin); r.Code != 200 {
					t.Fatalf("admin %s: %d", route.host, r.Code)
				}
			}
			if r := verifyRequest(t, mux, "missing-project--8842.dev."+verifyBaseHost, "/", member); r.Code != 404 {
				t.Fatalf("missing: %d", r.Code)
			}
			withoutWorkspace := verifyMux(service.New(authSvc, projects, service.WithShares(shares)))
			if r := verifyRequest(t, withoutWorkspace, routes[0].host, routes[0].uri, member); r.Code != 403 {
				t.Fatalf("missing authorizer: %d", r.Code)
			}
		})
	}
}

// newPermissions returns the permission service over an in-memory policy,
// with the definitions the workspace tool ports check.
func newPermissions(t *testing.T, identity *authservice.Service, projects projectDirectory) *coreaccess.Service {
	t.Helper()
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(), projectservice.PermissionDefinitions(), workspaceaccessservice.PermissionDefinitions(),
	)
	if err != nil {
		t.Fatal(err)
	}
	permissions, err := coreaccess.NewService(context.Background(), registry, &policyStore{}, identity, projectMembership{projects: projects})
	if err != nil {
		t.Fatal(err)
	}
	return permissions
}

// verifyMux serves /auth/verify from svc.
func verifyMux(svc *service.Service) *http.ServeMux {
	mux := http.NewServeMux()
	transport.New(svc, transport.Config{SessionToken: sessionCookie}).RegisterRoutes(mux)
	return mux
}

// adminContext is a request context acting as the administrator.
func adminContext() context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("admin@example.com"))
}

// sessionCookie reads the auth feature's session cookie, as the wiring's
// session reader does.
func sessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(auth.SessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
