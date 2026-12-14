package app

import (
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hostports"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/hosttools"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/integration/marketplace"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"

	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
)

// ApplicationContainers is the container side of the applications feature:
// the installer that realizes installed copies in LXD containers and the host
// port allocator for their proxy devices.
type ApplicationContainers struct {
	Installer *containerinstall.Installer
	Ports     *hostports.Allocator
}

// newApplicationRoutes returns the applications feature's routes, with the
// launch route and the application origins served before platform routing.
// identify records the caller there, since the auth middleware does not run
// in front of them; it is nil without the auth service.
func newApplicationRoutes(deps Dependencies, identify func(http.Handler) http.Handler) *applicationstransport.Handler {
	web := applicationstransport.WebConfig{PublicHost: deps.PublicHostname}
	if deps.Services.Auth != nil {
		web.BaseURL = deps.Services.Auth.BaseURL()
		web.Identify = identify
	}
	return applicationstransport.New(deps.Services.Applications).WithWeb(web)
}

// newAgentApplicationRoutes returns the routes agents call applications
// through. Without the applications service they answer as unavailable.
func newAgentApplicationRoutes(deps Dependencies) *applicationstransport.AgentHandler {
	var applications applicationstransport.AgentApplications
	if deps.Services.Applications != nil {
		applications = deps.Services.Applications
	}
	return applicationstransport.NewAgentHandler(applications)
}

// NewApplicationBackends builds the process host that compiles application
// backends from catalog and runs them as child processes, keeping binaries and
// per-instance data under root. goTool overrides where the Go toolchain is
// found; environ is the environment the toolchain and backends start from;
// events receives the events backends publish, and nil refuses backends that
// declare publishers. The server's composition root and the application test
// helpers build their host through it.
func NewApplicationBackends(
	root string,
	catalog backendhost.Catalog,
	goTool string,
	environ func() []string,
	events backendhost.EventSink,
) *backendhost.Host {
	return backendhost.New(root, catalog, backendhost.Options{GoTool: goTool, Environ: environ, Events: events})
}

// NewApplicationContainers builds the installer over runner, reading scripts
// and skills from catalog, with the host tools an application declares
// installed beneath dataDir rather than into the host's own package set, and
// the host port allocator.
func NewApplicationContainers(runner containerinstall.Runner, catalog *applicationsservice.Catalog, dataDir string) ApplicationContainers {
	hostTools := hosttools.New(dataDir, hosttools.NewDownloader(http.DefaultClient, applications.HostToolDownloadIdleTimeout))
	return ApplicationContainers{
		Installer: containerinstall.New(runner, catalog, hostTools),
		Ports:     hostports.New(),
	}
}

// NewWorkspaceApplications builds the applications service that
// cmd/upgrade-workspaces restores project applications with after it replaced
// their containers: the server's catalog, including its stored packages, the
// installed copies in dataDir, and the container side over runner.
func NewWorkspaceApplications(dataDir string, runner containerinstall.Runner) (*applicationsservice.Service, error) {
	catalog, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), dataDir)
	if err != nil {
		return nil, err
	}
	containers := NewApplicationContainers(runner, catalog, dataDir)
	return applicationsservice.Open(dataDir, catalog, containers.Installer, nil, containers.Ports)
}

// applicationsMarketplace is the option that lets the applications service
// browse and download the public marketplace releases.
func applicationsMarketplace() applicationsservice.Option {
	return applicationsservice.WithMarketplace(marketplace.New(applications.MarketplaceReleasesURL))
}
