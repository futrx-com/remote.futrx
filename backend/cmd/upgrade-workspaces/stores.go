package main

import (
	"fmt"

	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/stores"
)

type workspaceStores struct {
	Projects     *projectservice.Service
	Applications applicationsservice.Store
}

// Workspace recycling runs while the backend owns conversation storage. Open
// only the project and application files required to rebuild its containers.
func newWorkspaceStores(dataDir, workspaceRoot string, containers projectservice.ContainerDependencies) (workspaceStores, error) {
	projects, err := projectservice.Open(dataDir, workspaceRoot, containers)
	if err != nil {
		return workspaceStores{}, err
	}
	applications, err := stores.NewApplicationStore(dataDir)
	if err != nil {
		return workspaceStores{}, fmt.Errorf("init applications store: %w", err)
	}
	return workspaceStores{Projects: projects, Applications: applications}, nil
}
