package storage

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// Repositories are the project's three file stores: metadata, secrets, and
// membership. The server and the offline workspace upgrade open them
// together.
type Repositories struct {
	Projects service.Repository
	Access   service.AccessRepository
	Secrets  service.SecretsRepository
}

// OpenRepositories opens the project's metadata, secret, and membership stores
// under dataDir, with project workspaces under workspaceRoot.
func OpenRepositories(dataDir, workspaceRoot string) (Repositories, error) {
	projects, err := NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		return Repositories{}, fmt.Errorf("init project store: %w", err)
	}
	secrets, err := NewSecretStore(dataDir)
	if err != nil {
		return Repositories{}, fmt.Errorf("init project secrets store: %w", err)
	}
	access, err := NewAccessStore(dataDir)
	if err != nil {
		return Repositories{}, fmt.Errorf("init project access store: %w", err)
	}
	return Repositories{Projects: projects, Secrets: secrets, Access: access}, nil
}
