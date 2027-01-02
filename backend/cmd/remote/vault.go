package main

import (
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/mail"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault/integration/upstream"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
	vaulttransport "github.com/futrx-com/remote.futrx.com/internal/modules/vault/transport"
)

// newVault opens the protected secrets and connects them to the projects they
// belong to and to the sites they are for.
func newVault(deps serviceDependencies, projects *projectservice.Service, permissions *coreaccess.Service, audit coreaudit.Recorder) (*vaultservice.Service, error) {
	client := upstream.New()
	return vaultservice.Open(deps.DataDir, deps.VaultKeyFile, vaultservice.Dependencies{
		Projects:   projects,
		Identities: deps.Auth,
		Authorizer: permissions,
		Upstream:   client,
		Streams:    client,
		Mail:       &mail.Client{DialContext: client.DialContext},
		BaseURL:    deps.AuthBaseURL,
		Audit:      audit,
	})
}

// newVaultRoutes returns the management routes of protected secrets, which
// the project routes serve, and the gateway agents use them through.
func newVaultRoutes(deps httpDependencies) (*vaulttransport.Handler, *vaulttransport.Gateway) {
	return vaulttransport.New(deps.Services.Vault), vaulttransport.NewGateway(deps.Services.Vault)
}
