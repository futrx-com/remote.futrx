package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/futrx-com/remote.futrx.com/internal/core/config"
	"time"

	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/modules/auth/integration/googleoauth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/modules/auth/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

// userDirectoryAdapter wraps *userservice.Service to satisfy auth.UserDirectory.
// AddBootstrapAdmin is the one method the regular user service does not expose
// directly because the bootstrap path has no adding administrator.
type userDirectoryAdapter struct {
	users *userservice.Service
}

// newAuthRoutes returns the auth module's routes: signing in and out, the
// session status, and the account security settings.
func newAuthRoutes(authService *authservice.Service) *authtransport.Handler {
	keyContext := oidc.ClientContext(context.Background(), &http.Client{Timeout: 10 * time.Second})
	clientID, clientSecret := config.AppleOAuthCredentials()
	return authtransport.New(authService, authservice.NewAppleAuthenticator(keyContext, authService.BaseURL(), clientID, clientSecret))
}

// newAuthMiddleware returns the auth middleware, which reads the browser
// session through the auth module.
func newAuthMiddleware(authService *authservice.Service) *coremiddleware.Auth {
	return coremiddleware.NewAuth(newBrowserSessions(authService))
}

// sessionToken returns the auth session token a request carries, for the
// modules that read the browser session themselves.
func sessionToken(r *http.Request) string {
	return authtransport.SessionToken(r)
}

// IsAdmin reports whether email belongs to an administrator.
func (a userDirectoryAdapter) IsAdmin(ctx context.Context, email string) (bool, error) {
	return a.users.IsAdmin(ctx, email)
}

// IsRegistered reports whether email belongs to a registered user.
func (a userDirectoryAdapter) IsRegistered(ctx context.Context, email string) (bool, error) {
	return a.users.IsRegistered(ctx, email)
}

// AddBootstrapAdmin registers email as the first administrator.
func (a userDirectoryAdapter) AddBootstrapAdmin(ctx context.Context, email string) error {
	_, err := a.users.Add(ctx, email, user.RoleAdmin, "")
	return err
}

// FirstAdmin returns the earliest administrator, or nil when there is none.
func (a userDirectoryAdapter) FirstAdmin(ctx context.Context) (*authservice.UserDirectoryEntry, error) {
	first, err := a.users.FirstAdmin(ctx)
	if err != nil || first == nil {
		return nil, err
	}
	return &authservice.UserDirectoryEntry{Email: first.Email}, nil
}

// newSetupTokenIssuer composes the operator-only setup-token use case over
// the auth files in dataDir and the user directory.
func newSetupTokenIssuer(
	ctx context.Context,
	dataDir string,
	users *userservice.Service,
	ttl time.Duration,
) (*authservice.SetupTokenIssuer, error) {
	if users == nil {
		return nil, errors.New("user directory is required")
	}
	return authservice.OpenSetupTokenIssuer(ctx, dataDir, userDirectoryAdapter{users: users}, ttl)
}

// newAuth composes the complete runtime auth service over the auth files in
// dataDir. Operator commands use newSetupTokenIssuer instead so they do not
// initialize unrelated auth capabilities or create a session key.
func newAuth(
	ctx context.Context,
	dataDir string,
	users *userservice.Service,
	baseURL string,
	options authOptions,
	auditOptions ...authservice.Option,
) (*authservice.Service, error) {
	baseURL, err := authservice.NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	var directory authservice.UserDirectory
	if users != nil {
		directory = userDirectoryAdapter{users: users}
	}
	return authservice.Open(
		ctx,
		dataDir,
		directory,
		func(clientID, clientSecret, redirectURL string) authservice.OAuthProvider {
			return googleoauth.New(clientID, clientSecret, redirectURL)
		},
		baseURL,
		authservice.Options{
			PendingLoginTTL:     options.PendingLoginTTL,
			EnrollmentTTL:       options.EnrollmentTTL,
			RecoveryCodeCount:   options.RecoveryCodeCount,
			SessionHistoryLimit: options.SessionHistoryLimit,
			SetupTokenTTL:       options.SetupTokenTTL,
		},
		auditOptions...,
	)
}

// newBrowserSessions supplies the browser identity and directory checks.
func newBrowserSessions(s *authservice.Service) coremiddleware.Sessions {
	return authtransport.NewSessions(s)
}
