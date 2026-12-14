package app

import usertransport "github.com/futrx-com/remote.futrx.com/internal/modules/user/transport"

// newUserRoutes returns the user directory routes.
func newUserRoutes(deps Dependencies) *usertransport.Handler {
	return usertransport.New(deps.Services.Users)
}
