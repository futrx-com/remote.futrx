package service

import "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"

// ide returns the IDE as a tool. Opening it is guarded like using a workspace
// tool, in a project or from a chat outside any project, under its own keys.
// Only its default differs: without an authorizer the IDE admits the system
// actor, where the tools deny everyone (see Service.RequireIDE).
func ide() tool {
	return tool{
		name:    workspaceaccess.IDE,
		project: projectDefinition(workspaceaccess.IDEPermission, "Open the project's IDE."),
		host:    hostDefinition(workspaceaccess.HostIDEPermission, "Open files from a host chat in the IDE."),
	}
}
