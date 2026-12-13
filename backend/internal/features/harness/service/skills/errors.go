package skills

import "errors"

// ErrInvalidProvider means the skills were asked for a harness that is not
// registered or does not run where the chat is.
var ErrInvalidProvider = errors.New("invalid skill provider")

// ErrProjectLookupUnavailable means a project's skills were asked for, but
// the catalog has no project or session lookup.
var ErrProjectLookupUnavailable = errors.New("project lookup unavailable")

// ErrProjectNotFound means the project the skills were asked for does not
// exist.
var ErrProjectNotFound = errors.New("project not found")

// ErrAuthenticationRequired means a project's skills were asked for without
// a signed-in session.
var ErrAuthenticationRequired = errors.New("authentication required")

// ErrProjectAccessDenied means the signed-in user may not use the project.
var ErrProjectAccessDenied = errors.New("project access denied")
