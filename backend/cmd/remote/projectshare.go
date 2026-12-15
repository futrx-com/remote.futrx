package main

import projectsharetransport "github.com/futrx-com/remote.futrx.com/internal/modules/projectshare/transport"

// newShareRoutes returns the project share link routes.
func newShareRoutes(deps httpDependencies) *projectsharetransport.Handler {
	return projectsharetransport.New(deps.Services.Shares, deps.PublicHostname)
}
