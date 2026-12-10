package tests

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// Project members may open the project's IDE until an administrator denies
// it; registered users may open files from a host chat in it until denied.
func TestIDEFollowsMembershipUntilDenied(t *testing.T) {
	permissions := newPermissions(t, coreaccess.State{})
	access := service.New(permissions)
	for _, tc := range []struct {
		email, projectID string
		want             error
	}{
		{memberEmail, projectID, nil},
		{outsiderEmail, projectID, coreaccess.ErrDenied},
		{memberEmail, otherProjectID, coreaccess.ErrDenied},
		{adminEmail, otherProjectID, nil},
		{memberEmail, "", nil},
		{outsiderEmail, "", nil},
		{strangerEmail, "", coreaccess.ErrDenied},
	} {
		if err := access.RequireIDE(as(tc.email), tc.projectID); !errors.Is(err, tc.want) {
			t.Fatalf("IDE for %s in %q = %v, want %v", tc.email, tc.projectID, err, tc.want)
		}
	}

	deny(t, permissions, memberEmail, workspaceaccess.IDEPermission, coreaccess.ProjectScope(projectID))
	if err := access.RequireIDE(as(memberEmail), projectID); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied project IDE = %v, want ErrDenied", err)
	}
	if err := access.RequireIDE(as(memberEmail), ""); err != nil {
		t.Fatalf("a project deny reached the host IDE: %v", err)
	}
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Terminal, projectID); err != nil {
		t.Fatalf("an IDE deny reached the terminal: %v", err)
	}

	deny(t, permissions, outsiderEmail, workspaceaccess.HostIDEPermission, coreaccess.PlatformScope())
	if err := access.RequireIDE(as(outsiderEmail), ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied host IDE = %v, want ErrDenied", err)
	}
}

// Opening the IDE in a project names workspace.ide.open at the project's
// scope; from a chat outside any project it names workspace.hostide.open at
// platform scope. The authorizer's answer is returned as it is.
func TestRequireIDEAsksForTheProjectOrHostPermission(t *testing.T) {
	for _, tc := range []struct {
		projectID string
		want      coreaccess.Check
	}{
		{projectID, coreaccess.Check{Permission: "workspace.ide.open", Scope: coreaccess.ProjectScope(projectID)}},
		{"", coreaccess.Check{Permission: "workspace.hostide.open", Scope: coreaccess.PlatformScope()}},
	} {
		policy := &recordingAuthorizer{err: coreaccess.ErrDenied}
		if err := service.New(policy).RequireIDE(context.Background(), tc.projectID); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("denied IDE in %q = %v, want ErrDenied", tc.projectID, err)
		}
		if len(policy.checks) != 1 || policy.checks[0] != tc.want {
			t.Fatalf("checks = %v, want %v", policy.checks, tc.want)
		}
	}
}

// Unlike the tools, the IDE without an authorizer still admits trusted system
// work, refuses users, and asks anonymous callers for an actor.
func TestRequireIDEWithoutAuthorizerAdmitsOnlySystemWork(t *testing.T) {
	for name, access := range map[string]*service.Service{
		"no authorizer": service.New(nil),
		"no service":    nil,
	} {
		for _, project := range []string{projectID, ""} {
			if err := access.RequireIDE(coreaccess.ContextWithSystemActor(context.Background()), project); err != nil {
				t.Fatalf("%s: system IDE in %q = %v, want allowed", name, project, err)
			}
			if err := access.RequireIDE(as(adminEmail), project); !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatalf("%s: user IDE in %q = %v, want ErrDenied", name, project, err)
			}
			if err := access.RequireIDE(context.Background(), project); !errors.Is(err, coreaccess.ErrActorRequired) {
				t.Fatalf("%s: anonymous IDE in %q = %v, want ErrActorRequired", name, project, err)
			}
		}
	}
}
