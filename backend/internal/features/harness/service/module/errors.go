package module

import "errors"

var (
	ErrInvalidCatalog = errors.New("invalid agent module catalog")
	ErrNoAccessGate   = errors.New("agent module catalog has no access-gate provider")
)

var (
	ErrInvalidFactory = errors.New("invalid agent module factory")
)
