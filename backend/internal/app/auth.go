package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	coremiddleware "github.com/futrx-com/remote.futrx.com/internal/core/transport/middleware"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/integration/googleoauth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	authtransport "github.com/futrx-com/remote.futrx.com/internal/features/auth/transport"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// userDirectoryAdapter wraps *userservice.Service to satisfy auth.UserDirectory.
// AddBootstrapAdmin is the one method the regular user service does not expose
// directly because the bootstrap path has no adding administrator.
type userDirectoryAdapter struct {
	users *userservice.Service
}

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

// NewSetupTokenIssuer composes the operator-only setup-token use case over
// the auth files in dataDir and the user directory.
func NewSetupTokenIssuer(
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

// NewAuth composes the complete runtime auth service over the auth files in
// dataDir. Operator commands use NewSetupTokenIssuer instead so they do not
// initialize unrelated auth capabilities or create a session key.
func NewAuth(
	ctx context.Context,
	dataDir string,
	users *userservice.Service,
	baseURL string,
	options AuthOptions,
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
