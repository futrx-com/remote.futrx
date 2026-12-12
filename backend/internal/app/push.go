package app

import pushtransport "github.com/futrx-com/remote.futrx.com/internal/features/push/transport"

// newPushRoutes returns the push notification routes.
func newPushRoutes(deps Dependencies) *pushtransport.Handler {
	return pushtransport.New(deps.Services.Push, deps.Services.Presence)
}
