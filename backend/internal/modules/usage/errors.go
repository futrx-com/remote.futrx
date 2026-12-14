package usage

import "errors"

var (
	ErrForbidden     = errors.New("not allowed to read this project's usage")
	ErrAdminRequired = errors.New("administrator access required")
	ErrUnavailable   = errors.New("usage ledger is unavailable")
	ErrInvalidTime   = errors.New("invalid time range")
	ErrInvalidPrice  = errors.New("invalid price entry")
)
