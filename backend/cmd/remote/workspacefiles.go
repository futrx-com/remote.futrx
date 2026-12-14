package main

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	workspacefilesservice "github.com/futrx-com/remote.futrx.com/internal/modules/workspacefiles/service"
	workspacefilestransport "github.com/futrx-com/remote.futrx.com/internal/modules/workspacefiles/transport"
)

// newWorkspaceFiles builds the workspace files module, which opens its host
// file store and its upload folder under the data directory, and its routes. The upload cap
// comes from UPLOAD_MAX_BYTES, which the command reads. Without the auth service the routes treat
// every caller as an administrator and uploads skip the upload gate.
func newWorkspaceFiles(deps httpDependencies, recorder coreaudit.Recorder) (*workspacefilestransport.Handler, error) {
	services := workspacefilesservice.Dependencies{
		Chats:           deps.Services.Chats,
		ChatAccess:      deps.Services.ChatAccess,
		WorkspaceAccess: deps.Services.WorkspaceAccess,
	}
	if deps.Services.Projects != nil {
		services.Projects = deps.Services.Projects
	}
	files, err := workspacefilesservice.Open(
		deps.DataDir,
		workspacefilesservice.Config{
			UploadMaxBytes: workspacefilesservice.ParseUploadMaxBytes(deps.UploadMaxBytes),
		},
		services,
		workspacefilesservice.WithAudit(recorder),
	)
	if err != nil {
		return nil, err
	}
	return workspacefilestransport.New(files, workspacefilestransport.Config{
		AuthenticationDisabled: deps.Services.Auth == nil,
	})
}
