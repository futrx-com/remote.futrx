package app

import usagetransport "github.com/futrx-com/remote.futrx.com/internal/features/usage/transport"

// newUsageRoutes returns the usage routes.
func newUsageRoutes(deps Dependencies) *usagetransport.Handler {
	return usagetransport.New(deps.Services.Usage)
}
