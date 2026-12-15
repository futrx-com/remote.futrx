package main

import (
	"net/http"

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

// newApplicationBackends builds the process host that compiles application
// backends from catalog and runs them as child processes, keeping binaries and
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

// applicationsMarketplace is the option that lets the applications service
// browse and download the public marketplace releases.
func applicationsMarketplace() applicationsservice.Option {
	return applicationsservice.WithMarketplace(marketplace.New(applications.MarketplaceReleasesURL))
}
