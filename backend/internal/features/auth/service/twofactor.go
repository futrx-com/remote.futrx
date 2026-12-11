package service

import (
	"context"
	"encoding/base32"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// TwoFactorAuthenticator owns TOTP enrollment, verification, and
// recovery-code policy for one account at a time. Mutex + in-memory cache
// per the LocalAdminAuthenticator shape: since accounts (unlike the single
// local admin) are numerous and unknown ahead of time, each account's
// record - including a confirmed "not enrolled" (nil) result - is cached
// lazily on first access, so accounts that never enroll pay at most one
// file read per process lifetime, not one per request.
type TwoFactorAuthenticator struct {
	store             TwoFactorStore
	issuer            string
	codec             SignedPayload[PendingEnrollment]
	enrollmentTTL     time.Duration
	recoveryCodeCount int

	// account serializes each account's read-modify-write of its record;
	// mu only guards the cache map itself.
	account keyedMutex

	mu    sync.RWMutex
	cache map[string]*TwoFactorRecord
}

// TwoFactorRecord is the persisted state of one account's TOTP enrollment:
// the raw secret (plaintext at rest - see plan Deviations, it must be
// recoverable to recompute HMAC codes) and the remaining recovery-code
// hashes.
type TwoFactorRecord struct {
	Secret             []byte   `json:"secret"`
	RecoveryCodeHashes []string `json:"recoveryCodeHashes"`
	EnabledAt          int64    `json:"enabledAt"`
	// LastUsedTOTPCounter is the time-step counter of the most recent code
	// accepted for a sign-in, so the same code cannot be replayed inside its
	// validity window. Zero for records written before replay tracking
	// existed, which simply means the next code is unconstrained.
	LastUsedTOTPCounter uint64 `json:"lastUsedTotpCounter,omitempty"`
}

// TwoFactorStore persists one TwoFactorRecord per enrolled account, keyed by
// email. Get returns (nil, nil) when the account has never enrolled - that
// absence is the correct "2FA not enabled" state, not an error.
type TwoFactorStore interface {
	Get(ctx context.Context, email string) (*TwoFactorRecord, error)
	Save(ctx context.Context, email string, record TwoFactorRecord) error
	Delete(ctx context.Context, email string) error
}

// TwoFactorEnrollmentCompletion is the outcome of confirming enrollment for
// an authenticated account. SessionCookieValue is set only when an existing
// account preference requires the current browser session to be tracked.
type TwoFactorEnrollmentCompletion struct {
	RecoveryCodes      []string
	SessionCookieValue string
}

// PendingEnrollment is the signed, stateless payload carried by an
// enrollment token between BeginEnrollment and ConfirmEnrollment - nothing
// is persisted server-side until the user proves possession of the
// authenticator app.
type PendingEnrollment struct {
	Email  string `json:"email"`
	Secret []byte `json:"secret"`
	Exp    int64  `json:"exp"`
}

// NewTwoFactorAuthenticator returns a TwoFactorAuthenticator that labels
// otpauth URIs with issuer and signs enrollment tokens with key.
func NewTwoFactorAuthenticator(
	store TwoFactorStore,
	issuer string,
	key []byte,
	enrollmentTTL time.Duration,
	recoveryCodeCount int,
) *TwoFactorAuthenticator {
	return &TwoFactorAuthenticator{
		store:             store,
		issuer:            issuer,
		codec:             NewPendingEnrollmentPayload(key),
		enrollmentTTL:     enrollmentTTL,
		recoveryCodeCount: recoveryCodeCount,
		cache:             map[string]*TwoFactorRecord{},
	}
}

// newRecoveryCodeSet generates count recovery codes and returns them with
// their hashes, in the same order.
func newRecoveryCodeSet(count int) (codes, hashes []string, err error) {
	codes, err = GenerateRecoveryCodes(count)
	if err != nil {
		return nil, nil, err
	}
	hashes = make([]string, len(codes))
	for i, code := range codes {
		hashes[i] = HashRecoveryCode(code)
	}
	return codes, hashes, nil
}

// Load returns email's TwoFactorRecord (nil if not enrolled), reading the
// store once and caching the result. It does not take the per-account lock.
func (a *TwoFactorAuthenticator) Load(ctx context.Context, email string) (*TwoFactorRecord, error) {
	email = NormalizeEmail(email)
	a.mu.RLock()
	if record, ok := a.cache[email]; ok {
		a.mu.RUnlock()
		return record, nil
	}
	a.mu.RUnlock()

	record, err := a.store.Get(ctx, email)
	if err != nil {
		return nil, err
	}
	a.SetCache(email, record)
	return record, nil
}

// SetCache replaces the cached TwoFactorRecord for email.
func (a *TwoFactorAuthenticator) SetCache(email string, record *TwoFactorRecord) {
	a.mu.Lock()
	a.cache[NormalizeEmail(email)] = record
	a.mu.Unlock()
}

// Cached reports the record cached for email without reading the store.
func (a *TwoFactorAuthenticator) Cached(email string) (*TwoFactorRecord, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	record, ok := a.cache[NormalizeEmail(email)]
	return record, ok
}

// Enabled reports whether email has completed TOTP enrollment.
func (a *TwoFactorAuthenticator) Enabled(ctx context.Context, email string) bool {
	record, err := a.Load(ctx, email)
	if err != nil {
		return false
	}
	return record != nil
}

// BeginEnrollment generates a fresh secret and returns a signed enrollment
// token (nothing persisted yet) along with the base32 secret and otpauth URI
// for QR/manual entry.
func (a *TwoFactorAuthenticator) BeginEnrollment(ctx context.Context, email string) (enrollmentToken, secretBase32, otpauthURL string, err error) {
	email = NormalizeEmail(email)
	if a.Enabled(ctx, email) {
		return "", "", "", auth.ErrTwoFactorAlreadyEnabled
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return "", "", "", err
	}
	token := a.codec.Sign(PendingEnrollment{
		Email:  email,
		Secret: secret,
		Exp:    time.Now().Add(a.enrollmentTTL).Unix(),
	})
	secretBase32 = base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	return token, secretBase32, TOTPProvisioningURI(a.issuer, email, secret), nil
}

// ConfirmEnrollment verifies the first code from the user's authenticator
// app, persists the TwoFactorRecord, and returns a fresh set of recovery
// codes (shown to the user exactly once).
//
// expectedEmail is the account the caller is authenticated as. It is checked
// before anything is written, so presenting another account's enrollment
// token cannot enroll a secret onto that account.
func (a *TwoFactorAuthenticator) ConfirmEnrollment(ctx context.Context, expectedEmail, enrollmentToken, code string) (recoveryCodes []string, email string, err error) {
	pending, verifyErr := a.codec.Verify(enrollmentToken)
	if verifyErr != nil {
		return nil, "", auth.ErrInvalidEnrollmentToken
	}
	if NormalizeEmail(pending.Email) != NormalizeEmail(expectedEmail) {
		return nil, "", auth.ErrEnrollmentTokenMismatch
	}
	if !VerifyTOTPCode(pending.Secret, code, time.Now()) {
		return nil, "", auth.ErrInvalidTwoFactorCode
	}
	defer a.account.lock(NormalizeEmail(pending.Email))()
	codes, hashes, err := newRecoveryCodeSet(a.recoveryCodeCount)
	if err != nil {
		return nil, "", err
	}
	record := TwoFactorRecord{
		Secret:             pending.Secret,
		RecoveryCodeHashes: hashes,
		EnabledAt:          time.Now().Unix(),
	}
	if err := a.store.Save(ctx, pending.Email, record); err != nil {
		return nil, "", err
	}
	a.SetCache(pending.Email, &record)
	return codes, pending.Email, nil
}

// VerifyChallenge checks code against email's TOTP secret, falling back to
// recovery-code consumption. usedRecoveryCode distinguishes the two so the
// caller can record the precise SignInMethod.
func (a *TwoFactorAuthenticator) VerifyChallenge(ctx context.Context, email, code string) (usedRecoveryCode bool, err error) {
	email = NormalizeEmail(email)
	// Held across load/verify/save so a recovery code cannot be redeemed
	// twice by two concurrent challenges.
	defer a.account.lock(email)()
	record, err := a.Load(ctx, email)
	if err != nil {
		return false, err
	}
	if record == nil {
		return false, auth.ErrTwoFactorNotEnabled
	}
	if counter, matched := verifyTOTPCounter(record.Secret, code, time.Now()); matched {
		// RFC 6238 SS5.2: a code is good for exactly one sign-in. Without this
		// an observed code stays usable for the rest of its ~90s window.
		if counter <= record.LastUsedTOTPCounter {
			return false, auth.ErrTwoFactorCodeReused
		}
		updated := *record
		updated.LastUsedTOTPCounter = counter
		if err := a.store.Save(ctx, email, updated); err != nil {
			return false, err
		}
		a.SetCache(email, &updated)
		return false, nil
	}
	remaining, ok := ConsumeRecoveryCode(record.RecoveryCodeHashes, code)
	if !ok {
		return false, auth.ErrInvalidTwoFactorCode
	}
	updated := *record
	updated.RecoveryCodeHashes = remaining
	if err := a.store.Save(ctx, email, updated); err != nil {
		return false, err
	}
	a.SetCache(email, &updated)
	return true, nil
}

// Disable requires proof of possession (a current TOTP code or an unused
// recovery code) before removing the account's TwoFactorRecord entirely.
func (a *TwoFactorAuthenticator) Disable(ctx context.Context, email, code string) error {
	email = NormalizeEmail(email)
	defer a.account.lock(email)()
	record, err := a.Load(ctx, email)
	if err != nil {
		return err
	}
	if record == nil {
		return auth.ErrTwoFactorNotEnabled
	}
	if !VerifyTOTPCode(record.Secret, code, time.Now()) {
		if _, ok := ConsumeRecoveryCode(record.RecoveryCodeHashes, code); !ok {
			return auth.ErrInvalidTwoFactorCode
		}
	}
	if err := a.store.Delete(ctx, email); err != nil {
		return err
	}
	a.SetCache(email, nil)
	return nil
}

// RegenerateRecoveryCodes replaces email's recovery codes with a fresh set,
// after verifying a current TOTP code.
func (a *TwoFactorAuthenticator) RegenerateRecoveryCodes(ctx context.Context, email, code string) ([]string, error) {
	email = NormalizeEmail(email)
	defer a.account.lock(email)()
	record, err := a.Load(ctx, email)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, auth.ErrTwoFactorNotEnabled
	}
	if !VerifyTOTPCode(record.Secret, code, time.Now()) {
		return nil, auth.ErrInvalidTwoFactorCode
	}
	codes, hashes, err := newRecoveryCodeSet(a.recoveryCodeCount)
	if err != nil {
		return nil, err
	}
	updated := *record
	updated.RecoveryCodeHashes = hashes
	if err := a.store.Save(ctx, email, updated); err != nil {
		return nil, err
	}
	a.SetCache(email, &updated)
	return codes, nil
}

// RecoveryCodesRemaining reports how many unused recovery codes email has,
// or 0 if 2FA is not enabled.
func (a *TwoFactorAuthenticator) RecoveryCodesRemaining(ctx context.Context, email string) int {
	record, err := a.Load(ctx, email)
	if err != nil || record == nil {
		return 0
	}
	return len(record.RecoveryCodeHashes)
}

// expired reports whether the enrollment token's expiry has passed at now.
func (p PendingEnrollment) expired(now time.Time) bool {
	return now.Unix() > p.Exp
}
