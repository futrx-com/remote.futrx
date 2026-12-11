package service

import (
	"context"
	"errors"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth/integration/googleoauth"
	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// userDirectoryAdapter wraps *userservice.Service to satisfy auth.UserDirectory.
// AddBootstrapAdmin is the one method the regular user service does not expose
// directly because the bootstrap path has no adding administrator.
type userDirectoryAdapter struct {
	users *userservice.Service
}

func (a userDirectoryAdapter) IsAdmin(ctx context.Context, email string) (bool, error) {
	return a.users.IsAdmin(ctx, email)
}

func (a userDirectoryAdapter) IsRegistered(ctx context.Context, email string) (bool, error) {
	return a.users.IsRegistered(ctx, email)
}

func (a userDirectoryAdapter) AddBootstrapAdmin(ctx context.Context, email string) error {
	_, err := a.users.Add(ctx, email, user.RoleAdmin, "")
	return err
}

func (a userDirectoryAdapter) FirstAdmin(ctx context.Context) (*authservice.UserDirectoryEntry, error) {
	list, err := a.users.List(ctx)
	if err != nil {
		return nil, err
	}
	var oldest *userservice.User
	for i := range list {
		candidate := &list[i]
		if candidate.Role != user.RoleAdmin {
			continue
		}
		if oldest == nil || candidate.AddedAt < oldest.AddedAt {
			oldest = candidate
		}
	}
	if oldest == nil {
		return nil, nil
	}
	return &authservice.UserDirectoryEntry{Email: oldest.Email}, nil
}

// NewSetupTokenIssuer composes the operator-only setup-token use case from
// its narrow persistence and user-directory dependencies.
func NewSetupTokenIssuer(
	ctx context.Context,
	store authservice.SetupTokenIssuerStore,
	users *userservice.Service,
	ttl time.Duration,
) (*authservice.SetupTokenIssuer, error) {
	if users == nil {
		return nil, errors.New("user directory is required")
	}
	return authservice.NewSetupTokenIssuer(ctx, store, userDirectoryAdapter{users: users}, ttl)
}

// NewAuth composes the complete runtime auth service. Operator commands use
// NewSetupTokenIssuer instead so they do not initialize unrelated auth
// capabilities or create a session key.
func NewAuth(
	ctx context.Context,
	store AuthStore,
	users *userservice.Service,
	baseURL string,
	twoFactor authservice.TwoFactorStore,
	sessionRegistry authservice.SessionRegistryStore,
	options AuthOptions,
	auditOptions ...authservice.Option,
) (*authservice.Service, error) {
	if store == nil {
		return nil, errors.New("authentication store is required")
	}
	baseURL, err := authservice.NormalizeBaseURL(baseURL)
	if err != nil {
		return nil, err
	}
	sessionKey, err := store.SessionKey(ctx)
	if err != nil {
		return nil, err
	}

	var directory authservice.UserDirectory
	if users != nil {
		directory = userDirectoryAdapter{users: users}
	}
	return authservice.New(
		ctx,
		store,
		directory,
		func(clientID, clientSecret, redirectURL string) authservice.OAuthProvider {
			return googleoauth.New(clientID, clientSecret, redirectURL)
		},
		baseURL,
		sessionKey,
		twoFactor,
		sessionRegistry,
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
