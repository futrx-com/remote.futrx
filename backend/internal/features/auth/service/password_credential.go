package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"time"
)

// pendingPasswordChange is the signed, stateless payload carried between a
// sign-in that proved a temporary password (by password or by Google) and
// CompleteInitialPasswordChange. Version makes it single-use: any set of the
// credential bumps it. Fingerprint additionally binds it to the exact stored
// hash, because removing an account deletes its credential and with it the
// version counter, so a re-invite restarts at version 1 and would otherwise
// accept a token minted for the previous incarnation.
type pendingPasswordChange struct {
	Email       string            `json:"email"`
	Sub         string            `json:"sub"`
	Method      auth.SignInMethod `json:"method"`
	Version     int64             `json:"version"`
	Fingerprint string            `json:"fp"`
	Exp         int64             `json:"exp"`
}

// passwordCredentialKind distinguishes local, invited and absent credentials.
type passwordCredentialKind int

// passwordCredential is the outcome of resolving which credential, if any,
// owns an email for password sign-in.
type passwordCredential struct {
	kind    passwordCredentialKind
	email   string
	hash    string
	account auth.AccountCredential // invited only
}

// passwordOwner is the credential a password change targets, verified and
// locked: the local administrator's, or an invited account's.
type passwordOwner struct {
	email string
	// user is the canonical identity of the replacement session, rather than
	// arbitrary caller metadata.
	user    User
	replace func(ctx context.Context, hash string) error
}

// expired reports whether the password-change token has expired.
func (p pendingPasswordChange) expired(now time.Time) bool {
	return now.Unix() > p.Exp
}

// passwordHashFingerprint identifies a stored hash without revealing it. The
// hash embeds a random salt, so two issues never share a fingerprint.
func passwordHashFingerprint(hash string) string {
	sum := sha256.Sum256([]byte(hash))
	return hex.EncodeToString(sum[:16])
}

// mustChange reports whether the caller must replace a temporary password.
func (c passwordCredential) mustChange() bool {
	return c.kind == auth.PasswordCredentialInvited && c.account.MustChangePassword
}

// user returns the identity associated with the credential.
func (c passwordCredential) user() User {
	if c.kind == auth.PasswordCredentialLocalAdmin {
		return localAdminUser(c.email)
	}
	return invitedUser(c.email)
}

// invitedUser builds the session identity of a password invitee.
func invitedUser(email string) User {
	return User{Email: NormalizeEmail(email), Sub: auth.SubjectPassword}
}

// signInMethodForSubject infers how a session's owner signed in when no fresh
// credential check is available: the local administrator and invited
// password accounts used a password and every other subject came through
// Google.
func signInMethodForSubject(subject string) auth.SignInMethod {
	if subject == auth.SubjectLocalAdmin || subject == auth.SubjectPassword {
		return auth.SignInMethodPassword
	}
	return auth.SignInMethodGoogle
}
