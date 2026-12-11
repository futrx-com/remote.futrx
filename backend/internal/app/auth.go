package app

import (
	"net/http"

	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
)

// newAuthRoutes returns the auth feature's routes: signing in and out, the
// session status, and the account security settings.
func newAuthRoutes(authService *authservice.Service) *authtransport.Handler {
	return authtransport.New(authService)
}

// newAuthMiddleware returns the auth middleware, which reads the browser
// session through the auth feature.
func newAuthMiddleware(authService *authservice.Service) *coremiddleware.Auth {
	return coremiddleware.NewAuth(authtransport.NewSessions(authService))
}

// sessionToken returns the auth session token a request carries, for the
// features that read the browser session themselves.
func sessionToken(r *http.Request) string {
	return authtransport.SessionToken(r)
}
