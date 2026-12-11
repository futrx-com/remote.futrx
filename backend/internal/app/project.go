// Package app connects feature implementations to their consumers.
package app

import (
	"fmt"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	projectstorage "github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
)

// ProjectRepositories holds the three file repositories used by the server and offline upgrade command.
type ProjectRepositories struct {
	Projects projectservice.Repository
	Access   projectservice.AccessRepository
	Secrets  projectservice.SecretsRepository
}

// NewProjectRepositories opens the project's metadata, secret, and membership stores.
func NewProjectRepositories(dataDir, workspaceRoot string) (ProjectRepositories, error) {
	projects, err := projectstorage.NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project store: %w", err)
	}
	secrets, err := projectstorage.NewSecretStore(dataDir)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project secrets store: %w", err)
	}
	access, err := projectstorage.NewAccessStore(dataDir)
	if err != nil {
		return ProjectRepositories{}, fmt.Errorf("init project access store: %w", err)
	}
	return ProjectRepositories{Projects: projects, Secrets: secrets, Access: access}, nil
}
