package main

import workspacehubtransport "github.com/futrx-com/remote.futrx.com/internal/modules/workspacehub/transport"

// newWorkspaceSocket returns the workspace socket, which streams the
// caller's view of the workspace.
func newWorkspaceSocket(deps httpDependencies) *workspacehubtransport.Handler {
	return workspacehubtransport.New(deps.Services.Workspace)
}
