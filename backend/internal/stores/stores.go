package stores

import (
	"fmt"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	serviceaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/service/harness/quota"

	"github.com/futrx-com/remote.futrx.com/internal/stores/fileagentquota"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
)

type Stores struct {
	Audit           serviceaudit.Store
	HarnessAPIKeys  harnessauth.APIKeyStore
	HarnessQuota    harnessquota.Repository
	HarnessAccounts harnessauth.AccountStore
	Permissions     servicepermission.Repository
}

func New(dataDir string) (Stores, error) {
	auditLog, err := serviceaudit.NewFileStore(dataDir)
	if err != nil {
		return Stores{}, fmt.Errorf("init audit store: %w", err)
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
		Audit:           auditLog,
		HarnessAPIKeys:  harnessCredentials,
		HarnessQuota:    harnessQuota,
		HarnessAccounts: harnessCredentials,
		Permissions:     permissions,
	}, nil
}
