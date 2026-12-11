package stores

import (
	"fmt"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	applicationsstorage "github.com/futrx-com/remote.futrx.com/internal/features/applications/storage"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/service/harness/quota"

	"github.com/futrx-com/remote.futrx.com/internal/stores/fileagentquota"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
)

type Stores struct {
	Audit            serviceaudit.Store
	Applications     applicationsservice.Store
	ApplicationTurns applicationsservice.AgentTurnRepository
	HarnessAPIKeys   harnessauth.APIKeyStore
	HarnessQuota     harnessquota.Repository
	HarnessAccounts  harnessauth.AccountStore
	Permissions      servicepermission.Repository
}

func New(dataDir string) (Stores, error) {
	auditLog, err := serviceaudit.NewFileStore(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init audit store: %w", err)
	}

	applications, err := applicationsstorage.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init applications store: %w", err)
	}

	permissions, err := servicepermission.NewFileStore(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init permissions store: %w", err)
	}

	harnessQuota, err := fileagentquota.New(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init agent quota store: %w", err)
	}

	harnessCredentials := fileauth.New(dataDir)
	return Stores{
		Audit:            auditLog,
		Applications:     applications,
		ApplicationTurns: applicationsstorage.NewTurnStore(dataDir),
		HarnessAPIKeys:   harnessCredentials,
		HarnessQuota:     harnessQuota,
		HarnessAccounts:  harnessCredentials,
		Permissions:      permissions,
	}, nil
}

// NewApplicationStore opens only the installed-applications store, for
// commands that rebuild project containers without the rest of the server's
// state.
func NewApplicationStore(dataDir string) (applicationsservice.Store, error) {
	store, err := applicationsstorage.New(dataDir)
	if err != nil {
		return nil, err
	}
	return store, nil
}
