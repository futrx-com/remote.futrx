package previewaccess

import "errors"

var (
	// ErrAuthenticationRequired means the request carries no valid session.
	ErrAuthenticationRequired = errors.New("authentication required")
	// ErrProjectNotFound means the preview host names no project.
	ErrProjectNotFound = errors.New("no such project")
	// ErrProjectAccessDenied means the caller is neither a member of the
	// project nor an administrator.
	ErrProjectAccessDenied = errors.New("forbidden - not a member of this project")
	// ErrAccountNotAuthorized means the session's account is not registered.
	ErrAccountNotAuthorized = errors.New("account not authorized")
	// ErrWorkspaceDenied marks a refusal by the workspace access policy. The
	// error it marks keeps the policy's own message.
	ErrWorkspaceDenied = errors.New("workspace access denied")
	// ErrApplicationDenied means an installed application answers on the port
	// and its permissions refuse the caller.
	ErrApplicationDenied = errors.New("forbidden - no permission to use this application")
)
