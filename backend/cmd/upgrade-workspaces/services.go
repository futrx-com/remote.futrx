package main

import (
	"github.com/futrx-com/remote.futrx.com/internal/app"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/applications/service"
	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/project/service"
)

// workspaceServices are the project and application services the upgrade
// rebuilds containers with.
type workspaceServices struct {
	Projects     *projectservice.Service
	Applications *applicationsservice.Service
}

// Workspace recycling runs while the backend owns conversation storage. Open
// only the project and application files required to rebuild its containers.
func openWorkspaceServices(
	dataDir, workspaceRoot string,
	lxcClient *corelxd.Client,
	containers projectservice.ContainerDependencies,
) (workspaceServices, error) {
	projects, err := projectservice.Open(dataDir, workspaceRoot, containers)
	if err != nil {
		return workspaceServices{}, err
	}
	// Recycling replaces the container. Restore every running project app from
	// the same catalog as the server, including its stored application packages.
	applications, err := app.NewWorkspaceApplications(dataDir, lxcClient)
	if err != nil {
		return workspaceServices{}, err
	}
	return workspaceServices{Projects: projects, Applications: applications}, nil
}
