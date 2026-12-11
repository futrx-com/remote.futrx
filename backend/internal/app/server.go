package app

import servertransport "github.com/futrx-com/remote.futrx.com/internal/features/server/transport"

// newServerRoutes returns the server routes: version, updates, and telemetry.
func newServerRoutes(deps Dependencies) *servertransport.Handler {
	return servertransport.New(deps.Services.Server)
}
