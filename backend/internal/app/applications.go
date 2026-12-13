package app

import (
	"net/http"

	applicationstransport "github.com/futrx-com/remote.futrx.com/internal/features/applications/transport"
)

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
