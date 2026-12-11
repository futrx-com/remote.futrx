package tests

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// allTools are the workspace tools RequireTool knows.
var allTools = []string{workspaceaccess.Terminal, workspaceaccess.Files, workspaceaccess.Git, workspaceaccess.Browser}

// Chats outside a project offered files and git history to every registered
// user before permissions existed; that stays the default until denied.
func TestHostToolsDefaultToRegisteredUsersUntilDenied(t *testing.T) {
	permissions := newPermissions(t, coreaccess.State{})
	access := service.New(permissions)
	for _, tool := range allTools {
		if err := access.RequireTool(as(memberEmail), tool, ""); err != nil {
			t.Fatalf("host %s for a member = %v, want allowed", tool, err)
		}
		if err := access.RequireTool(as(strangerEmail), tool, ""); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("host %s for an unregistered user = %v, want ErrDenied", tool, err)
		}
	}

	deny(t, permissions, memberEmail, workspaceaccess.HostFilesPermission, coreaccess.PlatformScope())
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Files, ""); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied host files = %v, want ErrDenied", err)
	}
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Files, projectID); err != nil {
		t.Fatalf("a host deny reached project files: %v", err)
	}
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Terminal, ""); err != nil {
		t.Fatalf("a files deny reached the host terminal: %v", err)
	}
	if err := access.RequireTool(as(adminEmail), workspaceaccess.Files, ""); err != nil {
		t.Fatalf("host files for an administrator = %v, want allowed", err)
	}
}

// Inside a project the tools follow membership: members may use them until an
// administrator denies one, and outsiders may not.
func TestProjectToolsFollowMembershipUntilDenied(t *testing.T) {
	permissions := newPermissions(t, coreaccess.State{})
	access := service.New(permissions)
	for _, tool := range allTools {
		if err := access.RequireTool(as(memberEmail), tool, projectID); err != nil {
			t.Fatalf("project %s for a member = %v, want allowed", tool, err)
		}
		if err := access.RequireTool(as(outsiderEmail), tool, projectID); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("project %s for an outsider = %v, want ErrDenied", tool, err)
		}
		if err := access.RequireTool(as(memberEmail), tool, otherProjectID); !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("%s in a project the member is not in = %v, want ErrDenied", tool, err)
		}
		if err := access.RequireTool(as(adminEmail), tool, otherProjectID); err != nil {
			t.Fatalf("project %s for an administrator = %v, want allowed", tool, err)
		}
		if err := access.RequireTool(context.Background(), tool, projectID); !errors.Is(err, coreaccess.ErrActorRequired) {
			t.Fatalf("project %s without an actor = %v, want ErrActorRequired", tool, err)
		}
	}

	deny(t, permissions, memberEmail, workspaceaccess.TerminalPermission, coreaccess.ProjectScope(projectID))
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Terminal, projectID); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied project terminal = %v, want ErrDenied", err)
	}
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Terminal, ""); err != nil {
		t.Fatalf("a project deny reached the host terminal: %v", err)
	}
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Browser, projectID); err != nil {
		t.Fatalf("a terminal deny reached the browser: %v", err)
	}
}

// A project check names the project's key at the project's scope; a check
// outside any project names the host key at platform scope.
func TestRequireToolAsksForTheProjectOrHostPermission(t *testing.T) {
	for _, tc := range []struct {
		tool, projectID string
		want            coreaccess.Check
	}{
		{workspaceaccess.Terminal, projectID, coreaccess.Check{Permission: "workspace.terminal.use", Scope: coreaccess.ProjectScope(projectID)}},
		{workspaceaccess.Terminal, "", coreaccess.Check{Permission: "workspace.hostterminal.use", Scope: coreaccess.PlatformScope()}},
		{workspaceaccess.Files, projectID, coreaccess.Check{Permission: "workspace.files.use", Scope: coreaccess.ProjectScope(projectID)}},
		{workspaceaccess.Files, "", coreaccess.Check{Permission: "workspace.hostfiles.use", Scope: coreaccess.PlatformScope()}},
		{workspaceaccess.Git, projectID, coreaccess.Check{Permission: "workspace.git.use", Scope: coreaccess.ProjectScope(projectID)}},
		{workspaceaccess.Git, "", coreaccess.Check{Permission: "workspace.hostgit.use", Scope: coreaccess.PlatformScope()}},
		{workspaceaccess.Browser, projectID, coreaccess.Check{Permission: "workspace.browser.use", Scope: coreaccess.ProjectScope(projectID)}},
		{workspaceaccess.Browser, "", coreaccess.Check{Permission: "workspace.hostbrowser.use", Scope: coreaccess.PlatformScope()}},
	} {
		t.Run(tc.tool+"/"+tc.projectID, func(t *testing.T) {
			policy := &recordingAuthorizer{}
			if err := service.New(policy).RequireTool(context.Background(), tc.tool, tc.projectID); err != nil {
				t.Fatalf("allowed check = %v", err)
			}
			if len(policy.checks) != 1 || policy.checks[0] != tc.want {
				t.Fatalf("checks = %v, want %v", policy.checks, tc.want)
			}
		})
	}
}

// The authorizer's answer is returned as it is, so callers can tell a denial
// from a policy that could not be read.
func TestRequireToolReturnsTheAuthorizersAnswer(t *testing.T) {
	unavailable := errors.New("policy unavailable")
	for _, want := range []error{coreaccess.ErrDenied, coreaccess.ErrActorRequired, unavailable} {
		policy := &recordingAuthorizer{err: want}
		if err := service.New(policy).RequireTool(context.Background(), workspaceaccess.Files, projectID); !errors.Is(err, want) {
			t.Fatalf("RequireTool = %v, want %v", err, want)
		}
	}
}

// A consumer that was never given an authorizer denies every tool, even to
// trusted system work.
func TestRequireToolWithoutAuthorizerDenies(t *testing.T) {
	for name, access := range map[string]*service.Service{
		"no authorizer": service.New(nil),
		"no service":    nil,
	} {
		for _, ctx := range []context.Context{context.Background(), as(adminEmail), coreaccess.ContextWithSystemActor(context.Background())} {
			for _, tool := range allTools {
				for _, project := range []string{projectID, ""} {
					if err := access.RequireTool(ctx, tool, project); !errors.Is(err, coreaccess.ErrDenied) {
						t.Fatalf("%s: %s in %q = %v, want ErrDenied", name, tool, project, err)
					}
				}
			}
		}
	}
}

// Only the four workspace tools have permissions. Anything else, including the
// IDE, which has its own check, is refused without asking the authorizer.
func TestRequireToolRefusesUnknownTools(t *testing.T) {
	for _, name := range []string{workspaceaccess.IDE, "", "Files", "shell"} {
		policy := &recordingAuthorizer{}
		err := service.New(policy).RequireTool(as(adminEmail), name, projectID)
		if !errors.Is(err, coreaccess.ErrUnknownPermission) {
			t.Fatalf("RequireTool(%q) = %v, want ErrUnknownPermission", name, err)
		}
		if len(policy.checks) != 0 {
			t.Fatalf("RequireTool(%q) asked the authorizer: %v", name, policy.checks)
		}
	}
}
