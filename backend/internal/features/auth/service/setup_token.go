package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// SetupTokenGuard owns the first-boot setup token: it issues one, checks a
// presented token against the stored hash, and marks it used. All state lives
// in the store rather than in memory, so a token issued by the CLI in a
// separate process is honoured by the already-running server without a
// restart.
type SetupTokenGuard struct {
	store SetupTokenStore
	ttl   time.Duration
	now   func() time.Time
}

// SetupTokenStore persists the single first-boot setup token. SetupToken
// returns (nil, nil) when none has been issued - that absence is the correct
// "no setup pending" state, not an error.
type SetupTokenStore interface {
	SetupToken(context.Context) (*auth.SetupTokenRecord, error)
	SaveSetupToken(context.Context, auth.SetupTokenRecord) error
}

// SetupTokenIssuerStore is the narrow persistent state needed by the
// operator-only setup-token workflow. In particular, it does not expose the
// session key or OAuth configuration required by the full auth service.
type SetupTokenIssuerStore interface {
	SetupTokenStore
	LocalAdmin(context.Context) (*auth.LocalAdminCredential, error)
}

// SetupTokenAdminDirectory is the one directory query needed to decide
// whether a first-boot claim must be authorized by a setup token.
type SetupTokenAdminDirectory interface {
	FirstAdmin(context.Context) (*UserDirectoryEntry, error)
}

// SetupTokenIssuer owns the operator workflow around the token guard: issue a
// token only while no local credential or directory administrator can
// authorize the claim. Keeping this use case separate lets the setup-token
// CLI depend on setup state alone rather than constructing OAuth, sessions,
// and two-factor authentication.
type SetupTokenIssuer struct {
	tokens               *SetupTokenGuard
	admins               SetupTokenAdminDirectory
	localAdminConfigured func() bool
}

// NewSetupTokenGuard returns a SetupTokenGuard that issues tokens valid for
// ttl. A nil now defaults to time.Now.
func NewSetupTokenGuard(store SetupTokenStore, ttl time.Duration, now func() time.Time) *SetupTokenGuard {
	if now == nil {
		now = time.Now
	}
	return &SetupTokenGuard{store: store, ttl: ttl, now: now}
}

// OpenSetupTokenIssuer builds the standalone setup-token use case over the
// auth files in dataDir, without opening the rest of the auth state.
func OpenSetupTokenIssuer(
	ctx context.Context,
	dataDir string,
	admins SetupTokenAdminDirectory,
	ttl time.Duration,
) (*SetupTokenIssuer, error) {
	return NewSetupTokenIssuer(ctx, storage.New(dataDir), admins, ttl)
}

// NewSetupTokenIssuer builds the standalone setup-token use case. It loads
// local-admin presence once because the CLI performs one command and exits;
// the server uses newSetupTokenIssuer with its live in-memory auth state.
func NewSetupTokenIssuer(
	ctx context.Context,
	store SetupTokenIssuerStore,
	admins SetupTokenAdminDirectory,
	ttl time.Duration,
) (*SetupTokenIssuer, error) {
	if store == nil {
		return nil, errors.New("setup token store is required")
	}
	if admins == nil {
		return nil, errors.New("admin directory is required")
	}
	if err := validateSetupTokenTTL(ttl); err != nil {
		return nil, err
	}
	credential, err := store.LocalAdmin(ctx)
	if err != nil {
		return nil, err
	}
	return newSetupTokenIssuer(
		NewSetupTokenGuard(store, ttl, time.Now),
		admins,
		func() bool { return credential != nil },
	), nil
}

// newSetupTokenIssuer returns a SetupTokenIssuer that asks
// localAdminConfigured for the current local-admin state.
func newSetupTokenIssuer(
	tokens *SetupTokenGuard,
	admins SetupTokenAdminDirectory,
	localAdminConfigured func() bool,
) *SetupTokenIssuer {
	return &SetupTokenIssuer{
		tokens:               tokens,
		admins:               admins,
		localAdminConfigured: localAdminConfigured,
	}
}

// validateSetupTokenTTL returns an error unless ttl is positive.
func validateSetupTokenTTL(ttl time.Duration) error {
	if ttl <= 0 {
		return errors.New("setup token TTL must be positive")
	}
	return nil
}

// hashSetupToken reduces a token to what gets persisted. A plain digest is the
// right tool here, unlike for passwords: the token carries a full 32 bytes of
// entropy, so there is no dictionary to slow an attacker down with.
func hashSetupToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ttlValue is how long a token this guard issues stays valid.
func (g *SetupTokenGuard) ttlValue() time.Duration { return g.ttl }

// Issue generates a token, persists only its hash, and returns the plaintext.
// That return value is the single moment the token exists anywhere outside the
// terminal it gets printed to; it is never stored and never sent over HTTP.
func (g *SetupTokenGuard) Issue(ctx context.Context) (string, error) {
	raw := make([]byte, auth.SetupTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate setup token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	record := auth.SetupTokenRecord{
		Hash:      hashSetupToken(token),
		ExpiresAt: g.now().Add(g.ttl),
	}
	if err := g.store.SaveSetupToken(ctx, record); err != nil {
		return "", fmt.Errorf("%w: %w", auth.ErrSetupTokenUnavailable, err)
	}
	return token, nil
}

// Verify accepts presented only when it matches the stored hash and is neither
// expired nor already used. It does not mutate anything: the token is spent by
// Consume, and only once the claim it authorised has actually succeeded.
func (g *SetupTokenGuard) Verify(ctx context.Context, presented string) error {
	if presented == "" {
		return auth.ErrSetupTokenRequired
	}
	record, err := g.store.SetupToken(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", auth.ErrSetupTokenUnavailable, err)
	}
	if record == nil || record.Used || g.now().After(record.ExpiresAt) {
		return auth.ErrSetupTokenRequired
	}
	expected := []byte(record.Hash)
	actual := []byte(hashSetupToken(presented))
	if subtle.ConstantTimeCompare(expected, actual) != 1 {
		return auth.ErrSetupTokenRequired
	}
	return nil
}

// Consume marks the stored token used, which is what makes a token work
// exactly once even while it is still unexpired.
func (g *SetupTokenGuard) Consume(ctx context.Context) error {
	record, err := g.store.SetupToken(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", auth.ErrSetupTokenUnavailable, err)
	}
	if record == nil {
		return nil
	}
	record.Used = true
	if err := g.store.SaveSetupToken(ctx, *record); err != nil {
		return fmt.Errorf("%w: %w", auth.ErrSetupTokenUnavailable, err)
	}
	return nil
}

// EnsureSetupToken rotates the setup token while a first-boot claim is gated
// on it, and returns an empty token once another authority exists.
func (i *SetupTokenIssuer) EnsureSetupToken(ctx context.Context) (string, error) {
	if i.LocalAdminConfigured() || i.admins == nil {
		return "", nil
	}
	first, err := i.admins.FirstAdmin(ctx)
	if err != nil {
		return "", err
	}
	if first != nil {
		return "", nil
	}
	return i.tokens.Issue(ctx)
}

// SetupTokenTTL is how long a freshly issued setup token remains valid.
func (i *SetupTokenIssuer) SetupTokenTTL() time.Duration {
	return i.tokens.ttlValue()
}

// LocalAdminConfigured reports why a command found setup no longer pending.
func (i *SetupTokenIssuer) LocalAdminConfigured() bool {
	return i.localAdminConfigured != nil && i.localAdminConfigured()
}
