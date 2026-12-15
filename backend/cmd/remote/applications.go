package main

import (
	_ "embed"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
)

// newApplicationRoutes returns the applications module's routes, with the
// launch route and the application origins served before platform routing.
// identify records the caller there, since the auth middleware does not run
// in front of them; it is nil without the auth service.
func newApplicationRoutes(deps httpDependencies, identify func(http.Handler) http.Handler) *applicationstransport.Handler {
	web := applicationstransport.WebConfig{PublicHost: deps.PublicHostname}
	if deps.Services.Auth != nil {
		web.BaseURL = deps.Services.Auth.BaseURL()
		web.Identify = identify
	}
	return applicationstransport.New(deps.Services.Applications).WithWeb(web)
}

// newAgentApplicationRoutes returns the routes agents call applications
// through. Without the applications service they answer as unavailable.
func newAgentApplicationRoutes(deps httpDependencies) *applicationstransport.AgentHandler {
	var applications applicationstransport.AgentApplications
	if deps.Services.Applications != nil {
		applications = deps.Services.Applications
	}
	return applicationstransport.NewAgentHandler(applications)
}

// newApplicationBackends builds the process host that runs catalog backends
// as child processes, compiling source as needed and keeping binaries and
// per-instance data under root. goTool overrides where the Go toolchain is
// found; environ is the environment the toolchain and backends start from;
// events receives the events backends publish, and nil refuses backends that
// declare publishers.
func newApplicationBackends(
	root string,
	catalog backendhost.Catalog,
	goTool string,
	environ func() []string,
	events backendhost.EventSink,
) *backendhost.Host {
	return backendhost.New(root, catalog, backendhost.Options{GoTool: goTool, Environ: environ, Events: events})
}

// stagingKey is used only for explicitly pinned, local QA snapshots.
//
//go:embed staging-signing.pub
var stagingKey []byte

// applicationsMarketplace gives an explicit local QA pin priority over the network feed.
func applicationsMarketplace(dataDir, pin, base string) applicationsservice.Option {
	if pin != "" {
		return applicationsservice.WithMarketplace(marketplace.NewSnapshot(filepath.Join(dataDir, "marketplace-staging"), pin, stagingKey))
	}
	if base != "" {
		key, err := os.ReadFile(filepath.Join(dataDir, "marketplace-signing.pub"))
		if err != nil {
			log.Printf("cannot load marketplace public key: %v", err)
		}
		return applicationsservice.WithMarketplace(marketplace.NewDistribution(base, key, nil))
	}
	return applicationsservice.WithMarketplace(marketplace.New(applications.MarketplaceReleasesURL))
}
