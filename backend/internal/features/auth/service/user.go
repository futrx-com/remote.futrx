package service

//nolint:gosec // RFC 6238 mandates SHA-1 for TOTP interop with authenticator apps.

// User is a signed-in identity: email, provider subject, and optional profile
// name and picture.
type User struct {
	Email   string
	Sub     string
	Name    string
	Picture string
}

// UserDirectoryEntry is the minimal projection of the administrator exposed
// through auth status. It avoids leaking the full directory to anonymous
// callers.
type UserDirectoryEntry struct {
	Email string
}

// NotInvitedError is returned by Login when a Google OAuth flow succeeded
// but the resulting email is not in the users store. Surfaced to the
// frontend so the login screen can show a friendly "ask an admin" message.
type NotInvitedError struct {
	Email string
}

// Error returns a message asking the user to have an admin add their email.
func (e NotInvitedError) Error() string {
	return "not invited - ask an admin to add your email (" + e.Email + ")"
}
