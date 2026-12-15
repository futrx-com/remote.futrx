package main

import usagetransport "github.com/futrx-com/remote.futrx.com/internal/modules/usage/transport"

// newUsageRoutes returns the usage routes.
func newUsageRoutes(deps httpDependencies) *usagetransport.Handler {
	return usagetransport.New(deps.Services.Usage)
}
