package extensions

import "errors"

// ErrUnsupported means the harness manages no extensions, or not of this
// kind.
var ErrUnsupported = errors.New("harness does not manage this kind of extension")

// ErrInvalidReference means an install source or extension ID is empty or
// malformed.
var ErrInvalidReference = errors.New("invalid extension source or ID")
