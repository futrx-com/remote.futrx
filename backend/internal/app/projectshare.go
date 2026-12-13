package app

import projectsharetransport "github.com/futrx-com/remote.futrx.com/internal/features/projectshare/transport"

// newShareRoutes returns the project share link routes.
func newShareRoutes(deps Dependencies) *projectsharetransport.Handler {
	return projectsharetransport.New(deps.Services.Shares, deps.PublicHostname)
}
