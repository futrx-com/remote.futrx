package app

import emailtransport "github.com/futrx-com/remote.futrx.com/internal/features/email/transport"

// newEmailRoutes returns the email settings routes.
func newEmailRoutes(deps Dependencies) *emailtransport.Handler {
	return emailtransport.New(deps.Services.Email)
}
