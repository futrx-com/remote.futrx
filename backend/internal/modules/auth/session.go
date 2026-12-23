package auth

// SignInMethod records which factor(s) completed a login. The recovery-code
// variants are the precise, buildable signal for "someone bypassed the
// authenticator app" that the recovery-code alert fires on.
type SignInMethod string

// UsedRecoveryCode reports whether m is a sign-in completed with a recovery
// code.
func (m SignInMethod) UsedRecoveryCode() bool {
	return m == SignInMethodPasswordRecoveryCode || m == SignInMethodGoogleRecoveryCode || m == SignInMethodAppleRecoveryCode
}
