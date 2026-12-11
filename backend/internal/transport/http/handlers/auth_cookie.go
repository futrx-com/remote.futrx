package httphandlers

import (
	"context"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
	"net/http"
)

// callerEmailFromRequest reads the session cookie and returns the email it
// authenticates. Useful from any handler that needs to know "who is asking
// right now" without baking auth into its parameter list.
func callerEmailFromRequest(r *http.Request, auth *authservice.Service) (string, error) {
	return httptransport.NewPrincipalResolver(auth).Email(r)
}

// callerStateFromRequest returns the caller email and their isAdmin flag.
// Used by per-project handlers that need both bits and don't want to call
// the auth service twice.
func callerStateFromRequest(ctx context.Context, r *http.Request, auth *authservice.Service) (string, bool, error) {
	return httptransport.NewPrincipalResolver(auth).EmailAndAdmin(ctx, r)
}
