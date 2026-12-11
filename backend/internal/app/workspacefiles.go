package app

import (
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	workspacefilesservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
	workspacefilesstorage "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
	workspacefilestransport "github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/transport"
)

// newWorkspaceFiles builds the workspace files feature: its host file store,
// its upload folder under the data directory, and its routes. The upload cap
// comes from UPLOAD_MAX_BYTES, which the command reads. Without the auth service the routes treat
// every caller as an administrator and uploads skip the upload gate.
func newWorkspaceFiles(deps Dependencies, recorder coreaudit.Recorder) (*workspacefilestransport.Handler, error) {
	uploads, err := workspacefilesstorage.NewUploads(deps.DataDir)
	if err != nil {
		return nil, err
	}
	services := workspacefilesservice.Dependencies{
		Chats:           deps.Services.Chats,
		ChatAccess:      deps.Services.ChatAccess,
		WorkspaceAccess: deps.Services.WorkspaceAccess,
	}
	if deps.Services.Projects != nil {
		services.Projects = deps.Services.Projects
	}
	files := workspacefilesservice.New(
		workspacefilesservice.Config{
			UploadMaxBytes: workspacefilesservice.ParseUploadMaxBytes(deps.UploadMaxBytes),
		},
		workspacefilesstorage.New(),
		uploads,
		services,
		workspacefilesservice.WithAudit(recorder),
	)
	return workspacefilestransport.New(files, workspacefilestransport.Config{
		AuthenticationDisabled: deps.Services.Auth == nil,
	})
}
