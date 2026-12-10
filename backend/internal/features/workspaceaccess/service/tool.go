package service

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/rbac"
)

// tool is one workspace capability, such as the terminal, and the two
// permissions that guard it.
type tool struct {
	// name is how callers ask for the tool, such as workspaceaccess.Files.
	name string
	// project guards the tool inside a project, at that project's scope.
	project rbac.Definition
	// host guards the tool in chats outside any project, at platform scope.
	host rbac.Definition
}

// tools returns every workspace tool in the order its permissions are
// registered.
func tools() []tool {
	return []tool{
		{
			name:    workspaceaccess.Terminal,
			project: projectDefinition(workspaceaccess.TerminalPermission, "Use project terminal controls."),
			host:    hostDefinition(workspaceaccess.HostTerminalPermission, "Use terminal controls in chats outside a project."),
		},
		{
			name:    workspaceaccess.Files,
			project: projectDefinition(workspaceaccess.FilesPermission, "Use project files controls."),
			host:    hostDefinition(workspaceaccess.HostFilesPermission, "Use files controls in chats outside a project."),
		},
		{
			// Git guards nothing any more; see workspaceaccess.Git for why it
			// stays registered.
			name:    workspaceaccess.Git,
			project: projectDefinition(workspaceaccess.GitPermission, "Use project git controls."),
			host:    hostDefinition(workspaceaccess.HostGitPermission, "Use git controls in chats outside a project."),
		},
		{
			name:    workspaceaccess.Browser,
			project: projectDefinition(workspaceaccess.BrowserPermission, "Use project browser controls."),
			host:    hostDefinition(workspaceaccess.HostBrowserPermission, "Use browser controls in chats outside a project."),
		},
	}
}

// findTool returns the workspace tool called name.
func findTool(name string) (tool, bool) {
	for _, t := range tools() {
		if t.name == name {
			return t, true
		}
	}
	return tool{}, false
}

// projectDefinition declares a permission checked at a project's scope.
// Project members hold it until an administrator denies it, and a holder may
// delegate it.
func projectDefinition(key rbac.Key, description string) rbac.Definition {
	return rbac.Definition{
		Key:         key,
		Description: description,
		Scopes:      []rbac.ScopeKind{rbac.ScopeProject},
		Baseline:    rbac.BaselineProjectMember,
		Delegable:   true,
	}
}

// hostDefinition declares a permission for chats outside any project, checked
// at platform scope. Those chats have always offered the workspace tools to
// every registered user, so that stays the baseline and administrators may
// deny it. A holder may delegate it.
func hostDefinition(key rbac.Key, description string) rbac.Definition {
	return rbac.Definition{
		Key:         key,
		Description: description,
		Scopes:      []rbac.ScopeKind{rbac.ScopePlatform},
		Baseline:    rbac.BaselineAuthenticated,
		Delegable:   true,
	}
}

// definitions returns the tool's project and host permissions.
func (t tool) definitions() []rbac.Definition {
	return []rbac.Definition{t.project, t.host}
}

// check returns the permission check for using the tool in projectID, or in
// chats outside any project when projectID is empty.
func (t tool) check(projectID string) rbac.Check {
	if projectID == "" {
		return rbac.Check{Permission: t.host.Key, Scope: rbac.PlatformScope()}
	}
	return rbac.Check{Permission: t.project.Key, Scope: rbac.ProjectScope(projectID)}
}
