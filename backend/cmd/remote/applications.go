package main

import (
	"net/http"
	"net/url"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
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

// applicationLaunchURL names application origins the way the web gateway
// serves them, under the host and scheme of baseURL.
func applicationLaunchURL(baseURL string) applicationsservice.LaunchURL {
	base, err := url.Parse(baseURL)
	return func(projectSlug, subdomain string) string {
		if err != nil {
			return ""
		}
		host := coretransport.ApplicationHost(projectSlug, subdomain, base.Hostname())
		if host == "" {
			return ""
		}
		scheme := "https"
		if base.Scheme == "http" {
			scheme = "http"
		}
		return scheme + "://" + host + "/"
	}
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

// newApplicationBackends runs the executables from the verified catalog.
func newApplicationBackends(root string, catalog backendhost.Catalog, events backendhost.EventSink) *backendhost.Host {
	return backendhost.New(root, catalog, backendhost.Options{Events: events})
}

// applicationsMarketplace uses the same fixed feed and key as the host migration.
func applicationsMarketplace() applicationsservice.Option {
	return applicationsservice.WithMarketplace(marketplace.New())
}
