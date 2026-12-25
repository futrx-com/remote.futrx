package main

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/integration/hostfs"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	serverservice "github.com/futrx-com/remote.futrx.com/internal/modules/server/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/upstream"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	vaulttransport "github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
)

// newVault opens the protected secrets and connects them to the projects they
// belong to and to the sites they are for.
func newVault(
	deps serviceDependencies, projects *projectservice.Service, permissions *coreaccess.Service,
	server *serverservice.Service, audit coreaudit.Recorder,
) (*vaultservice.Service, error) {
	return vaultservice.Open(deps.DataDir, deps.VaultKeyFile, vaultservice.Dependencies{
		Projects:   projects,
		Identities: deps.Auth,
		Authorizer: permissions,
		Upstream:   upstream.New(),
		BaseURL:    deps.AuthBaseURL,
		ReadSetup:  hostfs.ReadWorkspaceSetup,
		Updating:   server.Blocked,
		Audit:      audit,
	})
}

// newVaultRoutes returns the management routes of protected secrets, which
// the project routes serve, and the gateway agents use them through.
func newVaultRoutes(deps httpDependencies) (*vaulttransport.Handler, *vaulttransport.Gateway) {
	return vaulttransport.New(deps.Services.Vault), vaulttransport.NewGateway(deps.Services.Vault)
}
