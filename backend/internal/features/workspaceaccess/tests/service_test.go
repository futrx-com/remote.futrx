package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/rbac"
)

// Stored policy names these keys, and administrators read these descriptions,
// so every field is spelled out here rather than derived from the code under
// test.
func TestPermissionDefinitionsAreUnchanged(t *testing.T) {
	project := func(key rbac.Key, description string) rbac.Definition {
		return rbac.Definition{Key: key, Description: description, Scopes: []rbac.ScopeKind{rbac.ScopeProject}, Baseline: rbac.BaselineProjectMember, Delegable: true}
	}
	host := func(key rbac.Key, description string) rbac.Definition {
		return rbac.Definition{Key: key, Description: description, Scopes: []rbac.ScopeKind{rbac.ScopePlatform}, Baseline: rbac.BaselineAuthenticated, Delegable: true}
	}
	want := []rbac.Definition{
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
	registry, err := rbac.NewRegistry(rbac.ManagementDefinitions(), service.PermissionDefinitions())
	if err != nil {
		t.Fatalf("the definitions do not register beside the management permissions: %v", err)
	}
	for key, scope := range map[rbac.Key]rbac.ScopeKind{
		workspaceaccess.IDEPermission:          rbac.ScopeProject,
		workspaceaccess.HostIDEPermission:      rbac.ScopePlatform,
		workspaceaccess.TerminalPermission:     rbac.ScopeProject,
		workspaceaccess.HostTerminalPermission: rbac.ScopePlatform,
		workspaceaccess.FilesPermission:        rbac.ScopeProject,
		workspaceaccess.HostFilesPermission:    rbac.ScopePlatform,
		workspaceaccess.GitPermission:          rbac.ScopeProject,
		workspaceaccess.HostGitPermission:      rbac.ScopePlatform,
		workspaceaccess.BrowserPermission:      rbac.ScopeProject,
		workspaceaccess.HostBrowserPermission:  rbac.ScopePlatform,
	} {
		definition, ok := registry.Lookup(key)
		if !ok || !reflect.DeepEqual(definition.Scopes, []rbac.ScopeKind{scope}) {
			t.Errorf("%s: registered=%v scopes=%v, want only %s", key, ok, definition.Scopes, scope)
		}
	}
}

// Git guards nothing any more, but stored policy may still name its keys, and
// a stored permission that is not registered stops the server from starting.
func TestStoredPolicyNamingEveryKeyStillLoads(t *testing.T) {
	var stored rbac.State
	for i, definition := range service.PermissionDefinitions() {
		scope := rbac.PlatformScope()
		if definition.SupportsScope(rbac.ScopeProject) {
			scope = rbac.ProjectScope(projectID)
		}
		stored.Assignments = append(stored.Assignments, rbac.Assignment{
			ID: string(rune('a' + i)), UserEmail: memberEmail, Permission: definition.Key, Effect: rbac.Deny, Scope: scope,
		})
	}

	permissions := newPermissions(t, stored)
	access := service.New(permissions)
	if err := access.RequireTool(as(memberEmail), workspaceaccess.Git, projectID); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("stored git deny = %v, want ErrDenied", err)
	}

	withoutFeature := rbac.MustRegistry(rbac.ManagementDefinitions())
	_, err := rbac.NewService(context.Background(), withoutFeature, &policyStore{state: stored}, directory{}, membership{})
	if !errors.Is(err, rbac.ErrInvalidState) {
		t.Fatalf("startup without the workspace definitions = %v, want ErrInvalidState", err)
	}
}
