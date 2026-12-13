package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

var localAdminEmailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// LocalAdminAuthenticator owns the local credential and its claim/login
// invariants. Service delegates to it to preserve the public facade.
type LocalAdminAuthenticator struct {
	store       LocalAdminStore
	users       UserDirectory
	setupTokens *SetupTokenGuard

	mu         sync.RWMutex
	credential *auth.LocalAdminCredential
	dummyHash  string
	claimMu    sync.Mutex
}

// ClaimRequest carries the inputs of a local-admin claim. They are all
// strings, so grouping them keeps a call site from silently transposing two
// of them - a mistake the compiler cannot catch on a positional list.
type ClaimRequest struct {
	Email    string
	Password string
	// SetupToken is the one-time token printed to the server terminal on
	// first boot. It is the only thing authorising a claim while the user
	// directory is still empty and no administrator exists to vouch for one.
	SetupToken string
	// AuthorizedEmail is the caller's own session email. It matters only once
	// an administrator already exists, when the claim must be authorised by
	// that administrator rather than being open to anyone.
	AuthorizedEmail string
}

// LocalAdminStore persists the single local administrator credential.
type LocalAdminStore interface {
	ReplaceLocalAdmin(ctx context.Context, expected, next auth.LocalAdminCredential) error
	LocalAdmin(context.Context) (*auth.LocalAdminCredential, error)
	CreateLocalAdmin(context.Context, auth.LocalAdminCredential) error
	// DeleteLocalAdmin removes only the credential that exactly matches the
	// expected value. It is reserved for compensating a failed claim.
	DeleteLocalAdmin(context.Context, auth.LocalAdminCredential) error
}

// newLocalAdminAuthenticator returns a LocalAdminAuthenticator seeded with the
// stored credential, which is nil while the server is unclaimed.
func newLocalAdminAuthenticator(
	store LocalAdminStore,
	users UserDirectory,
	setupTokens *SetupTokenGuard,
	credential *auth.LocalAdminCredential,
) *LocalAdminAuthenticator {
	return &LocalAdminAuthenticator{
		store: store, users: users, setupTokens: setupTokens, credential: credential,
	}
}

// localAdminUser returns the User for the local administrator, whose Sub is
// always "local-admin".
func localAdminUser(email string) User {
	return User{Email: NormalizeEmail(email), Sub: "local-admin"}
}

// NormalizeEmail trims surrounding whitespace from email and lowercases it.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// setDummyHash sets the hash login checks passwords against while no
// credential exists, so login does the same work either way.
func (a *LocalAdminAuthenticator) setDummyHash(hash string) {
	a.mu.Lock()
	a.dummyHash = hash
	a.mu.Unlock()
}

// claim creates the local administrator credential unless one exists. On
// first boot req needs a valid setup token, spent on success; otherwise only
// the first admin may claim, for their own email. claimMu serializes claims.
func (a *LocalAdminAuthenticator) claim(ctx context.Context, req ClaimRequest) (User, error) {
	email := NormalizeEmail(req.Email)
	if !localAdminEmailPattern.MatchString(email) {
		return User{}, errors.New("valid admin email is required")
	}

	a.claimMu.Lock()
	defer a.claimMu.Unlock()
	a.mu.RLock()
	alreadyClaimed := a.credential != nil
	a.mu.RUnlock()
	if alreadyClaimed {
		return User{}, auth.ErrLocalAdminAlreadyClaimed
	}

	if a.users == nil {
		return User{}, errors.New("users directory is not configured")
	}
	first, err := a.users.FirstAdmin(ctx)
	if err != nil {
		return User{}, err
	}
	// Two different things can authorise a claim. Once an administrator
	// exists, they vouch for it. On a genuinely first boot nobody can, and
	// the token printed to the server terminal is the only thing standing
	// between whoever loads the page first and ownership of the server.
	tokenGated := first == nil
	if tokenGated {
		if err := a.setupTokens.Verify(ctx, req.SetupToken); err != nil {
			return User{}, err
		}
	} else {
		authorizedEmail := NormalizeEmail(req.AuthorizedEmail)
		isAdmin, authErr := a.users.IsAdmin(ctx, authorizedEmail)
		if authErr != nil {
			return User{}, authErr
		}
		if !isAdmin || authorizedEmail != email || email != NormalizeEmail(first.Email) {
			return User{}, auth.ErrAdminClaimUnauthorized
		}
	}
	passwordHash, err := HashPassword(req.Password)
	if err != nil {
		return User{}, err
	}

	credential := auth.LocalAdminCredential{Email: email, PasswordHash: passwordHash}
	if err := a.store.CreateLocalAdmin(ctx, credential); err != nil {
		return User{}, err
	}

	registered, err := a.users.IsRegistered(ctx, email)
	if err != nil {
		return User{}, a.abortClaim(ctx, credential, err)
	}
	if !registered {
		if err := a.users.AddBootstrapAdmin(ctx, email); err != nil {
			return User{}, a.abortClaim(ctx, credential, err)
		}
	}
	a.setCredential(&credential)
	if tokenGated {
		// Only now is the claim irreversible, so only now may the token be
		// spent: every path above this line is one the operator can retry.
		// Failing to mark it used is deliberately not fatal - the credential
		// is already written, and the already-claimed check at the top of
		// this method rejects every later attempt regardless.
		_ = a.setupTokens.Consume(ctx)
	}
	return localAdminUser(email), nil
}

// abortClaim deletes the credential a failed claim wrote and returns claimErr.
// If that rollback fails it re-syncs the in-memory credential from the store
// and joins the rollback (and any reload) error to claimErr.
func (a *LocalAdminAuthenticator) abortClaim(
	ctx context.Context,
	credential auth.LocalAdminCredential,
	claimErr error,
) error {
	rollbackCtx := context.WithoutCancel(ctx)
	rollbackErr := a.store.DeleteLocalAdmin(rollbackCtx, credential)
	if rollbackErr == nil {
		return claimErr
	}

	// A failed compare-and-delete means the durable state is uncertain. Reload
	// it so this process cannot advertise an unclaimed state that a restart
	// would interpret as configured.
	persisted, reconcileErr := a.store.LocalAdmin(rollbackCtx)
	if reconcileErr == nil {
		a.setCredential(persisted)
	} else {
		a.setCredential(&credential)
	}

	errs := []error{
		claimErr,
		fmt.Errorf("roll back local admin credential: %w", rollbackErr),
	}
	if reconcileErr != nil {
		errs = append(errs, fmt.Errorf("reload local admin credential: %w", reconcileErr))
	}
	return errors.Join(errs...)
}

// setCredential stores a copy of credential under a.mu; nil clears it.
func (a *LocalAdminAuthenticator) setCredential(credential *auth.LocalAdminCredential) {
	var copy *auth.LocalAdminCredential
	if credential != nil {
		value := *credential
		copy = &value
	}
	a.mu.Lock()
	a.credential = copy
	a.mu.Unlock()
}

// login checks email and password against the local credential, always
// running the password hash check (against the dummy hash when unclaimed).
// Any mismatch returns auth.ErrInvalidCredentials.
func (a *LocalAdminAuthenticator) login(email, password string) (User, error) {
	a.mu.RLock()
	credential := a.credential
	hash := a.dummyHash
	if credential != nil {
		copy := *credential
		credential = &copy
		hash = copy.PasswordHash
	}
	a.mu.RUnlock()

	passwordOK, err := VerifyPassword(hash, password)
	if err != nil {
		return User{}, auth.ErrInvalidCredentials
	}
	emailOK := credential != nil && NormalizeEmail(email) == credential.Email
	if !emailOK || !passwordOK {
		return User{}, auth.ErrInvalidCredentials
	}
	return localAdminUser(credential.Email), nil
}

// configured reports whether the local administrator has been claimed.
func (a *LocalAdminAuthenticator) configured() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.credential != nil
}

// isLocalAdmin reports whether email, once normalized, is the local
// administrator's.
func (a *LocalAdminAuthenticator) isLocalAdmin(email string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.credential != nil && a.credential.Email == NormalizeEmail(email)
}

// adminEmail returns the local administrator's email and true, or "" and
// false while unclaimed.
func (a *LocalAdminAuthenticator) adminEmail() (string, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.credential == nil {
		return "", false
	}
	return a.credential.Email, true
}

// verifyPassword snapshots and verifies the password credential. The caller
// holds claimMu across verification and replacement to serialize changes.
func (a *LocalAdminAuthenticator) verifyPassword(email, password string) (auth.LocalAdminCredential, error) {
	a.mu.RLock()
	if a.credential == nil || a.credential.Email != NormalizeEmail(email) {
		a.mu.RUnlock()
		return auth.LocalAdminCredential{}, auth.ErrPasswordSignInUnavailable
	}
	credential := *a.credential
	a.mu.RUnlock()
	ok, err := VerifyPassword(credential.PasswordHash, password)
	if err != nil || !ok {
		return auth.LocalAdminCredential{}, auth.ErrCurrentPasswordIncorrect
	}
	return credential, nil
}

// replacePassword requires claimMu held by the workflow; durable replacement
// must succeed before the in-memory credential changes.
func (a *LocalAdminAuthenticator) replacePassword(ctx context.Context, expected auth.LocalAdminCredential, hash string) error {
	next := auth.LocalAdminCredential{Email: expected.Email, PasswordHash: hash}
	if err := a.store.ReplaceLocalAdmin(ctx, expected, next); err != nil {
		return err
	}
	a.setCredential(&next)
	return nil
}
