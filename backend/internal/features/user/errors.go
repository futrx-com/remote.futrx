package user

import "errors"

var (
	// ErrInvalidEmail means an address is not shaped like an email.
	ErrInvalidEmail = errors.New("invalid email")
	// ErrInvalidRole means a role is neither admin nor empty.
	ErrInvalidRole = errors.New("invalid role (must be admin or member)")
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

var (
	// ErrInvalidMethod reports a sign-in method that is neither google nor
	// password.
	ErrInvalidMethod = errors.New("method must be 'google' or 'password'")
	// ErrResetSelf refuses an administrator resetting their own account; they
	// change their password instead.
	ErrResetSelf = errors.New("you cannot reset your own password; use Change password")
	// ErrResetLocalAdmin refuses to reset the local administrator, whose
	// password is never issued by anyone else.
	ErrResetLocalAdmin = errors.New("the local administrator's password cannot be reset")
	// ErrAccountNotCreated reports a password invite that failed after the user
	// was added, and was rolled back.
	ErrAccountNotCreated = errors.New("account was not created")
	// ErrAccountNotRolledBack reports a failed invite whose rollback also
	// failed: the user exists without a usable credential and must be removed
	// by hand.
	ErrAccountNotRolledBack = errors.New("account was not created and could not be rolled back")
)
var ErrCredentialIssue = errors.New("could not issue temporary password")
