// Package auth holds the constants and sentinel errors of the auth module.
// Every layer of the module imports it.
package auth

import "time"

// Cookies the module sets.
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
	SignInMethodApple                = "apple"
	SignInMethodAppleTOTP            = "apple+totp"
	SignInMethodAppleRecoveryCode    = "apple+recovery-code"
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

// Account-security limits the deployment applies.
const (
	// PendingLoginTTL is the lifetime of the token that bridges a completed
	// first factor and the second-factor challenge.
	PendingLoginTTL = 5 * time.Minute
	// EnrollmentTTL is the lifetime of a pending TOTP enrollment.
	EnrollmentTTL = 10 * time.Minute
	// RecoveryCodeCount is how many one-time recovery codes are issued as a
	// set at enrollment or regeneration.
	RecoveryCodeCount = 10
	// SessionHistoryLimit is how many sign-ins each account's history keeps,
	// newest first.
	SessionHistoryLimit = 20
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

// Apple OAuth endpoints, cookie scope, and sign-in attempt lifetime.
const (
	AppleIssuer       = "https://appleid.apple.com"
	AppleStateCookie  = "__Secure-remote_apple_state"
	AppleCallbackPath = "/auth/apple/callback"
	AppleAttemptTTL   = 10 * time.Minute
)
