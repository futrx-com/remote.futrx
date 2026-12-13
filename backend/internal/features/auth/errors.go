package auth

import "errors"

// Signing in and the local administrator.
var (
	ErrOAuthConfigNotFound         = errors.New("oauth config not found")
	ErrLocalAdminAlreadyClaimed    = errors.New("local admin is already configured")
	ErrLocalAdminCredentialChanged = errors.New("local admin credential no longer matches")
	ErrAdminClaimUnauthorized      = errors.New("an existing administrator must authorize local password setup")
	ErrInvalidCredentials          = errors.New("invalid email or password")
	ErrPasswordTooShort            = errors.New("password must be at least 12 characters")
	ErrPasswordTooLong             = errors.New("password is too long")
	ErrInvalidOAuthConfig          = errors.New("Google OAuth client ID and client secret are required")
	ErrGoogleOAuthDisabled         = errors.New("Google sign-in is not configured")
	ErrLocalAdminPasswordOnly      = errors.New("the local administrator must sign in with a password")
	ErrSessionSuperseded           = errors.New("session superseded by a newer sign-in")
	ErrInvalidPendingLogin         = errors.New("invalid or expired pending login")
)

// The first-boot setup token.
var (
	// ErrSetupTokenRequired is returned for every rejected token - missing,
	// wrong, expired, or already used. They deliberately share one error so a
	// caller cannot probe the difference.
	ErrSetupTokenRequired = errors.New("a valid setup token is required; run: sudo remote setup-token")
	// ErrSetupTokenUnavailable means the token state could not be read or
	// written. Claims fail closed on it rather than falling through.
	ErrSetupTokenUnavailable = errors.New("setup token state is unavailable")
)

// Two-factor authentication and the Security tab.
var (
	ErrTwoFactorNotEnabled     = errors.New("two-factor authentication is not enabled")
	ErrTwoFactorAlreadyEnabled = errors.New("two-factor authentication is already enabled")
	ErrInvalidTwoFactorCode    = errors.New("invalid two-factor code")
	ErrTwoFactorCodeReused     = errors.New("two-factor code has already been used")
	ErrInvalidEnrollmentToken  = errors.New("invalid or expired enrollment token")
	ErrEnrollmentTokenMismatch = errors.New("enrollment token does not match the current session")
	// ErrRecoveryCodeAlertRequiresTwoFactor rejects an alert preference that
	// cannot fire until the account has recovery codes.
	ErrRecoveryCodeAlertRequiresTwoFactor = errors.New("enable two-factor authentication before turning on the recovery-code alert")
)

var (
	ErrSessionRevoked                    = errors.New("session revoked by a password change")
	ErrPasswordSignInUnavailable         = errors.New("this account does not sign in with a password")
	ErrCurrentPasswordIncorrect          = errors.New("current password is incorrect")
	ErrTwoFactorCodeRequired             = errors.New("two-factor code required")
	ErrPasswordReuse                     = errors.New("new password must differ from the current password")
	ErrPasswordNotChanged                = errors.New("password not changed")
	ErrPasswordNotChangedSessionsRevoked = errors.New("password not changed; other sessions were signed out")
	ErrPasswordChangedSessionFailed      = errors.New("password changed; sign in again with your new password")
)

var ErrPasswordChangeRequired = errors.New("password change required")
var ErrTemporaryPasswordLocalAdmin = errors.New("the local administrator cannot be given a temporary password")
var ErrInvalidPasswordChange = errors.New("invalid or expired password change")
var ErrAccountCredentialChanged = errors.New("account password no longer matches")
