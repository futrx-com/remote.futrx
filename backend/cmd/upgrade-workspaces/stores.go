package main

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/app"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/stores"
)

type workspaceStores struct {
	Projects       projectservice.Repository
	ProjectSecrets projectservice.SecretsRepository
	ProjectAccess  projectservice.AccessRepository
	Applications   applicationsservice.Store
}

// Workspace recycling runs while the backend owns conversation storage. Open
// only the project and application files required to rebuild its containers.
func newWorkspaceStores(dataDir, workspaceRoot string) (workspaceStores, error) {
	projectStores, err := app.NewProjectRepositories(dataDir, workspaceRoot)
	if err != nil {
		return workspaceStores{}, err
	}
	applications, err := stores.NewApplicationStore(dataDir)
	if err != nil {
		return workspaceStores{}, fmt.Errorf("init applications store: %w", err)
	}
	return workspaceStores{
		Projects: projectStores.Projects, ProjectSecrets: projectStores.Secrets,
		ProjectAccess: projectStores.Access, Applications: applications,
	}, nil
}
