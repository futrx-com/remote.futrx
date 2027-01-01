package main

import (
	"github.com/futrx-com/remote.futrx.com/cmd/internal/applicationstack"
	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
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
	dataDir, workspaceRoot, publicHost string,
	lxcClient *corelxd.Client,
	containers projectservice.ContainerDependencies,
) (workspaceServices, error) {
	projects, err := projectservice.Open(dataDir, workspaceRoot, containers)
	if err != nil {
		return workspaceServices{}, err
	}
	// A new container and its setup script need the addresses of protected
	// secrets as much as the plain secrets.
	protected, err := vaultservice.OpenBeside(dataDir, vaultservice.Dependencies{Projects: projects})
	if err != nil {
		return workspaceServices{}, err
	}
	projects.SetProtectedSecrets(protected)
	// Recycling replaces the container. Restore every running project app from
	// the same catalog as the server, including its stored application packages.
	catalog, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), dataDir)
	if err != nil {
		return workspaceServices{}, err
	}
	installation := applicationstack.New(lxcClient, catalog, dataDir)
	installation.Installer.WithPublicHost(publicHost)
	applications, err := applicationsservice.Open(dataDir, catalog, installation.Installer, nil, installation.Ports)
	if err != nil {
		return workspaceServices{}, err
	}
	return workspaceServices{Projects: projects, Applications: applications}, nil
}
