package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// Stored policy names these keys, and administrators read these descriptions,
// so every field is spelled out here rather than derived from the code under
// test.
func TestPermissionDefinitionsAreUnchanged(t *testing.T) {
	project := func(key coreaccess.Key, description string) coreaccess.Definition {
		return coreaccess.Definition{Key: key, Description: description, Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember, Delegable: true}
	}
	host := func(key coreaccess.Key, description string) coreaccess.Definition {
		return coreaccess.Definition{Key: key, Description: description, Scopes: []coreaccess.ScopeKind{coreaccess.ScopePlatform}, Baseline: coreaccess.BaselineAuthenticated, Delegable: true}
	}
	want := []coreaccess.Definition{
		project("workspace.ide.open", "Open the project's IDE."),
		host("workspace.hostide.open", "Open files from a host chat in the IDE."),
		project("workspace.terminal.use", "Use project terminal controls."),
		host("workspace.hostterminal.use", "Use terminal controls in chats outside a project."),
		project("workspace.files.use", "Use project files controls."),
		host("workspace.hostfiles.use", "Use files controls in chats outside a project."),
		project("workspace.git.use", "Use project git controls."),
		host("workspace.hostgit.use", "Use git controls in chats outside a project."),
		project("workspace.browser.use", "Use project browser controls."),
		host("workspace.hostbrowser.use", "Use browser controls in chats outside a project."),
	}
	if got := service.PermissionDefinitions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("definitions changed:\n got %#v\nwant %#v", got, want)
	}
}

// The exported key constants are what other packages compare and assign, so
// each must name a definition the registry actually holds.
func TestKeyConstantsNameRegisteredPermissions(t *testing.T) {
	registry, err := coreaccess.NewRegistry(coreaccess.ManagementDefinitions(), service.PermissionDefinitions())
	if err != nil {
		t.Fatalf("the definitions do not register beside the management permissions: %v", err)
	}
	for key, scope := range map[coreaccess.Key]coreaccess.ScopeKind{
		workspaceaccess.IDEPermission:          coreaccess.ScopeProject,
		workspaceaccess.HostIDEPermission:      coreaccess.ScopePlatform,
		workspaceaccess.TerminalPermission:     coreaccess.ScopeProject,
		workspaceaccess.HostTerminalPermission: coreaccess.ScopePlatform,
		workspaceaccess.FilesPermission:        coreaccess.ScopeProject,
		workspaceaccess.HostFilesPermission:    coreaccess.ScopePlatform,
		workspaceaccess.GitPermission:          coreaccess.ScopeProject,
		workspaceaccess.HostGitPermission:      coreaccess.ScopePlatform,
		workspaceaccess.BrowserPermission:      coreaccess.ScopeProject,
		workspaceaccess.HostBrowserPermission:  coreaccess.ScopePlatform,
	} {
		definition, ok := registry.Lookup(key)
		if !ok || !reflect.DeepEqual(definition.Scopes, []coreaccess.ScopeKind{scope}) {
			t.Errorf("%s: registered=%v scopes=%v, want only %s", key, ok, definition.Scopes, scope)
		}
	}
}

// Git guards nothing any more, but stored policy may still name its keys, and
// a stored permission that is not registered stops the server from starting.
func TestStoredPolicyNamingEveryKeyStillLoads(t *testing.T) {
	var stored coreaccess.State
	for i, definition := range service.PermissionDefinitions() {
		scope := coreaccess.PlatformScope()
		if definition.SupportsScope(coreaccess.ScopeProject) {
			scope = coreaccess.ProjectScope(projectID)
		}
		stored.Assignments = append(stored.Assignments, coreaccess.Assignment{
			ID: string(rune('a' + i)), UserEmail: memberEmail, Permission: definition.Key, Effect: coreaccess.Deny, Scope: scope,
		})
	}

	permissions := newPermissions(t, stored)
	access := service.New(permissions)
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Git, projectID); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("stored git deny = %v, want ErrDenied", err)
	}

	withoutFeature := coreaccess.MustRegistry(coreaccess.ManagementDefinitions())
	_, err := coreaccess.NewService(context.Background(), withoutFeature, &policyStore{state: stored}, directory{}, membership{})
	if !errors.Is(err, coreaccess.ErrInvalidState) {
		t.Fatalf("startup without the workspace definitions = %v, want ErrInvalidState", err)
	}
}
