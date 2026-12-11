package service

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// GoogleAuthenticator owns Google OAuth provider configuration and the invited
// user login policy. Service delegates to it to preserve the public facade.
type GoogleAuthenticator struct {
	store        OAuthConfigStore
	users        UserDirectory
	factory      OAuthProviderFactory
	baseURL      string
	isLocalAdmin func(string) bool

	mu       sync.RWMutex
	provider OAuthProvider
	config   OAuthConfig
}

// OAuthConfig holds the persisted Google OAuth client ID and secret.
type OAuthConfig struct {
	GoogleClientID     string `json:"googleClientId"`
	GoogleClientSecret string `json:"googleClientSecret"`
}

// OAuthConfigStore persists the Google OAuthConfig. OAuthConfig returns
// auth.ErrOAuthConfigNotFound when none has been saved.
type OAuthConfigStore interface {
	OAuthConfig(context.Context) (OAuthConfig, error)
	SaveOAuthConfig(context.Context, OAuthConfig) error
}

// OAuthProvider is a configured OAuth client: it builds the consent URL and
// exchanges an authorization code for the signed-in User.
type OAuthProvider interface {
	AuthCodeURL(state string) string
	ExchangeUser(ctx context.Context, code string) (User, error)
}

// OAuthProviderFactory builds an OAuthProvider from client credentials and a
// redirect URL.
type OAuthProviderFactory func(clientID, clientSecret, redirectURL string) OAuthProvider

// newGoogleAuthenticator loads any saved OAuthConfig from store and builds the
// provider when it has both a client ID and secret. A missing config is not an
// error; Google sign-in simply stays disabled.
func newGoogleAuthenticator(
	ctx context.Context,
	store OAuthConfigStore,
	users UserDirectory,
	factory OAuthProviderFactory,
	baseURL string,
	isLocalAdmin func(string) bool,
) (*GoogleAuthenticator, error) {
	config, err := store.OAuthConfig(ctx)
	if err != nil && !errors.Is(err, auth.ErrOAuthConfigNotFound) {
		return nil, err
	}
	authenticator := &GoogleAuthenticator{
		store:        store,
		users:        users,
		factory:      factory,
		baseURL:      baseURL,
		isLocalAdmin: isLocalAdmin,
	}
	if err == nil && config.GoogleClientID != "" && config.GoogleClientSecret != "" {
		authenticator.config = config
		authenticator.provider = factory(
			config.GoogleClientID,
			config.GoogleClientSecret,
			baseURL+"/auth/google/callback",
		)
	}
	return authenticator, nil
}

// authCodeURL returns the provider's consent URL for state, or
// auth.ErrGoogleOAuthDisabled when Google sign-in is not configured.
func (a *GoogleAuthenticator) authCodeURL(state string) (string, error) {
	a.mu.RLock()
	provider := a.provider
	a.mu.RUnlock()
	if provider == nil {
		return "", auth.ErrGoogleOAuthDisabled
	}
	return provider.AuthCodeURL(state), nil
}

// login exchanges code for the Google user and applies the invited-user policy
// in authorize. It returns auth.ErrGoogleOAuthDisabled when Google sign-in is
// not configured, and an error if the provider returned no email.
func (a *GoogleAuthenticator) login(ctx context.Context, code string) (User, error) {
	a.mu.RLock()
	provider := a.provider
	a.mu.RUnlock()
	if provider == nil {
		return User{}, auth.ErrGoogleOAuthDisabled
	}
	user, err := provider.ExchangeUser(ctx, code)
	if err != nil {
		return User{}, err
	}
	if strings.TrimSpace(user.Email) == "" {
		return User{}, errors.New("OAuth provider returned no email")
	}
	if err := a.authorize(ctx, user); err != nil {
		return User{}, err
	}
	return user, nil
}

// Google is only an invited-user login. It can never claim the server or
// silently promote the first Google account to administrator.
func (a *GoogleAuthenticator) authorize(ctx context.Context, user User) error {
	if a.users == nil {
		return errors.New("users directory is not configured")
	}
	if a.isLocalAdmin(user.Email) {
		return auth.ErrLocalAdminPasswordOnly
	}
	registered, err := a.users.IsRegistered(ctx, user.Email)
	if err != nil {
		return err
	}
	if !registered {
		return NotInvitedError{Email: user.Email}
	}
	return nil
}

// configure trims and validates config, saves it, and swaps in a provider built
// from it. Empty or oversized values return auth.ErrInvalidOAuthConfig.
func (a *GoogleAuthenticator) configure(ctx context.Context, config OAuthConfig) error {
	config.GoogleClientID = strings.TrimSpace(config.GoogleClientID)
	config.GoogleClientSecret = strings.TrimSpace(config.GoogleClientSecret)
	if config.GoogleClientID == "" || config.GoogleClientSecret == "" ||
		len(config.GoogleClientID) > 1024 || len(config.GoogleClientSecret) > 4096 {
		return auth.ErrInvalidOAuthConfig
	}
	if err := a.store.SaveOAuthConfig(ctx, config); err != nil {
		return err
	}
	provider := a.factory(config.GoogleClientID, config.GoogleClientSecret, a.baseURL+"/auth/google/callback")
	a.mu.Lock()
	a.config = config
	a.provider = provider
	a.mu.Unlock()
	return nil
}

// enabled reports whether a Google OAuth provider is configured.
func (a *GoogleAuthenticator) enabled() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.provider != nil
}

// clientID returns the configured Google OAuth client ID, or "" if none.
func (a *GoogleAuthenticator) clientID() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config.GoogleClientID
}
