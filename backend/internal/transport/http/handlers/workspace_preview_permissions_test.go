package httphandlers

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	authfeature "github.com/futrx-com/remote.futrx.com/internal/features/auth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

func TestWorkspacePreviewEnforcesCurrentPolicyAndRevocation(t *testing.T) {
	for _, tc := range []struct {
		port int
		key  rbac.Key
	}{{8842, workspaceaccess.IDEPermission}, {8843, "workspace.terminal.use"}, {8844, "workspace.files.use"}, {9222, "workspace.browser.use"}} {
		t.Run(fmt.Sprint(tc.port), func(t *testing.T) {
			f := newMembershipRoutesFixture(t)
			project, err := f.projects.Get(context.Background(), projectservice.ID(f.projectID))
			if err != nil {
				t.Fatal(err)
			}
			h := &authVerifyHandler{auth: f.auth, access: authservice.NewAccessVerifier(f.auth, f.projects).WithWorkspaceAccess(workspaceaccessservice.New(f.permissions)), shares: &shareAuthorizerStub{validToken: "shared", allows: true}}
			cookie := func(email string) *http.Cookie {
				value, err := f.auth.IssueSession(context.Background(), authservice.User{Email: email}, authfeature.SignInMethodPassword, "", "")
				if err != nil {
					t.Fatal(err)
				}
				return &http.Cookie{Name: authfeature.SessionCookieName, Value: value}
			}
			member, admin, outsider := cookie("member@example.com"), cookie("admin@example.com"), cookie("outsider@example.com")
			routes := []struct{ host, uri string }{
				{project.Slug + fmt.Sprint("--", tc.port, ".dev.") + verifyBaseHost, "/?share=shared"},
			}
			for _, route := range routes {
				for _, test := range []struct {
					cookie *http.Cookie
					status int
				}{{nil, 302}, {member, 200}, {admin, 200}, {outsider, 403}} {
					r := verifyRequest(t, h, route.host, route.uri, test.cookie)
					if r.Code != test.status {
						t.Fatalf("%s%s: %d want %d: %s", route.host, route.uri, r.Code, test.status, r.Body)
					}
				}
			}
			if _, err := f.permissions.SetAssignment(adminContext(), rbac.AssignmentInput{UserEmail: "member@example.com", Permission: tc.key, Effect: rbac.Deny, Scope: rbac.ProjectScope(f.projectID)}); err != nil {
				t.Fatal(err)
			}
			// Reuse the same session; revocation does not depend on signing in again.
			for _, route := range routes {
				if r := verifyRequest(t, h, route.host, route.uri, member); r.Code != 403 {
					t.Fatalf("revoked %s%s: %d %s", route.host, route.uri, r.Code, r.Body)
				}
				if r := verifyRequest(t, h, route.host, route.uri, admin); r.Code != 200 {
					t.Fatalf("admin %s: %d", route.host, r.Code)
				}
			}
			if r := verifyRequest(t, h, "missing-project--8842.dev."+verifyBaseHost, "/", member); r.Code != 404 {
				t.Fatalf("missing: %d", r.Code)
			}
			h.access = authservice.NewAccessVerifier(f.auth, f.projects)
			if r := verifyRequest(t, h, routes[0].host, routes[0].uri, member); r.Code != 403 {
				t.Fatalf("missing authorizer: %d", r.Code)
			}

		})
	}
}
