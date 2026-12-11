package service

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// Session is the signed payload of a session cookie: who signed in, when it
// was issued, and when it expires.
type Session struct {
	Email string `json:"email"`
	Sub   string `json:"sub"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
	// SID identifies this specific issued session. Empty for any session
	// signed before this field existed (those still verify fine) and for
	// accounts that have never turned on "single active session" or
	// "sign-in history" (see SecurityPreferences) - in both cases there is
	// nothing to look up in the session registry.
	SID string `json:"sid,omitempty"`
}

// Status is the auth state reported to the frontend: sign-in configuration,
// claim state, and the caller's identity when signed in.
type Status struct {
	Authenticated        bool           `json:"authenticated"`
	Claimed              bool           `json:"claimed"`
	LocalAdminConfigured bool           `json:"localAdminConfigured"`
	GoogleOAuthEnabled   bool           `json:"googleOAuthEnabled"`
	GoogleClientID       string         `json:"googleClientId,omitempty"`
	AdminEmail           string         `json:"adminEmail,omitempty"`
	Email                string         `json:"email,omitempty"`
	Sub                  string         `json:"sub,omitempty"`
	IsAdmin              bool           `json:"isAdmin,omitempty"`
	IsRegistered         bool           `json:"isRegistered,omitempty"`
	SecurityAlert        *SecurityAlert `json:"securityAlert,omitempty"`
}

// SignInMethod records which factor(s) completed a login. The recovery-code
// variants are the precise, buildable signal for "someone bypassed the
// authenticator app" that the recovery-code alert fires on.
type SignInMethod string

// expired reports whether the session's expiry has passed at now.
func (s Session) expired(now time.Time) bool {
	return now.Unix() > s.Exp
}

// usedRecoveryCode reports whether m is a sign-in completed with a recovery
// code.
func (m SignInMethod) usedRecoveryCode() bool {
	return m == auth.SignInMethodPasswordRecoveryCode || m == auth.SignInMethodGoogleRecoveryCode
}
