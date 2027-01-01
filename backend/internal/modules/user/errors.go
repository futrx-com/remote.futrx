package user

import "errors"

var (
	// ErrInvalidEmail means an address is not shaped like an email.
	ErrInvalidEmail = errors.New("invalid email")
	// ErrInvalidRole means a role is neither admin nor empty.
	ErrInvalidRole = errors.New("invalid role (must be admin or member)")
	// ErrInvalidName means a display name is too long or does not print.
	ErrInvalidName = errors.New("invalid name (use at most 80 printable characters)")
	// ErrTooManyNames means one request asked for too many display names.
	ErrTooManyNames = errors.New("too many emails in one request")
	// ErrAlreadyExists means the address is already in the directory.
	ErrAlreadyExists = errors.New("user already exists")
	// ErrNotFound means the address is not in the directory.
	ErrNotFound = errors.New("user not found")
	// ErrCannotDemoteLastAdmin means the change would leave the directory
	// without an administrator.
	ErrCannotDemoteLastAdmin = errors.New("cannot demote the last admin")
	// ErrCannotRemoveLastAdmin means the removal would leave the directory
	// without an administrator.
	ErrCannotRemoveLastAdmin = errors.New("cannot remove the last admin")
	// ErrAdminRequired means a caller who is not an administrator asked to
	// read or change the directory.
	ErrAdminRequired = errors.New("admin only")
	// ErrGoogleSignInRequired means an invitation was refused because Google
	// sign-in, the only way an invited user can sign in, is not configured.
	ErrGoogleSignInRequired = errors.New("configure Google sign-in before adding users")
	// ErrCannotDemoteLocalAdmin means a role change would take the
	// administrator role from the local administrator.
	ErrCannotDemoteLocalAdmin = errors.New("the local administrator cannot be demoted")
	// ErrCannotRemoveLocalAdmin means a removal named the local
	// administrator.
	ErrCannotRemoveLocalAdmin = errors.New("the local administrator cannot be removed")
)
