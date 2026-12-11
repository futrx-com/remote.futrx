// Package auth holds the constants and sentinel errors of the auth feature.
// Every layer of the feature imports it.
package auth

import "time"

// Cookies the feature sets.
const (
	// SessionCookieName carries the signed platform session.
	SessionCookieName = "remote_session"
	// StateCookieName carries the OAuth state between the Google redirect and
	// its callback.
	StateCookieName = "remote_oauth_state"
	// PendingTwoFactorCookieName carries the short-lived pending-login token
	// between a completed first factor (password/Google) and the 2FA challenge
	// endpoint. Its lifetime is PendingTwoFactorDuration.
	PendingTwoFactorCookieName = "remote_2fa_pending"
	// ShareCookieName carries the signed grant a public-preview visitor
	// receives after their share token was accepted once. It is set without a
	// Domain, so the browser scopes it to the single preview hostname it was
	// issued for and it never reaches the main application or another project.
	ShareCookieName = "remote_share"
	// ReturnToCookieName carries the post-login redirect target through the
	// Google sign-in round-trip.
	ReturnToCookieName = "return_to"
)

// LoginFailureWindow is how long failed password sign-ins and claims from one
// address count against its limit.
const LoginFailureWindow = 5 * time.Minute

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 1 << 16

// Sign-in methods record which factor(s) completed a login. The
// recovery-code variants are the precise, buildable signal for "someone
// bypassed the authenticator app" that the recovery-code alert fires on.
const (
	SignInMethodPassword             = "password"
	SignInMethodGoogle               = "google"
	SignInMethodPasswordTOTP         = "password+totp"
	SignInMethodGoogleTOTP           = "google+totp"
	SignInMethodPasswordRecoveryCode = "password+recovery-code"
	SignInMethodGoogleRecoveryCode   = "google+recovery-code"
)

// SessionDuration is how long a signed platform session stays valid.
const SessionDuration = 30 * 24 * time.Hour

// Local administrator passwords and their Argon2id hashing parameters.
const (
	PasswordMinRunes = 12
	PasswordMaxBytes = 1024
	ArgonMemoryKiB   = 19 * 1024
	ArgonIterations  = 2
	ArgonParallelism = 1
	ArgonSaltBytes   = 16
	ArgonKeyBytes    = 32
)

// SetupTokenBytes is the entropy behind the printed setup token. At 32 bytes
// the token is not guessable, so the rate limit in front of the claim
// endpoint is defence in depth rather than the thing standing between an
// attacker and the credential.
const SetupTokenBytes = 32

// TOTP (RFC 6238) parameters: secret size, code length, time step, and how
// many steps either side of now a code is still accepted.
const (
	TOTPSecretBytes = 20
	TOTPDigits      = 6
	TOTPStep        = 30 * time.Second
	TOTPSkewSteps   = 1
)

// RecoveryCodeAlphabet excludes visually ambiguous characters (0/O, 1/I/L)
// so codes are easy to transcribe by hand.
const RecoveryCodeAlphabet = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// RecoveryCodeGroups and RecoveryCodeGroupLen produce codes like
// "ABCD-EFGH-JKMN" - 12 alphabet characters, each drawn from a 32-symbol
// alphabet, for 12*log2(32) = 60 bits of entropy.
const (
	RecoveryCodeGroups   = 3
	RecoveryCodeGroupLen = 4
)

// SharePassDomain keeps share passes from verifying as platform sessions even
// though both are signed with DATA_DIR/session.key.
//
// This is the same separation signedPayload gives every other non-session
// payload, and it matters more here than anywhere: a share pass is handed to
// an anonymous visitor. Without a domain, a JSON body carrying "exp" would
// verify against the session codec, and the person holding a preview link
// would hold a session.
//
// The value is the one this fork already signs with. Upstream's other domains
// read "<name>/v1"; this one keeps its dot because changing it would change
// the MAC and quietly invalidate every share cookie a visitor is holding.
const SharePassDomain = "share-pass.v1"

// Folders in DATA_DIR that hold one JSON record per account.
const (
	SessionsDir  = "sessions"
	TwoFactorDir = "twofactor"
)
