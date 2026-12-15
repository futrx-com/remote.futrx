package input

import "errors"

// ErrTooLarge means an upload is over the platform's own size limit.
var ErrTooLarge = errors.New("attachment is too large")
