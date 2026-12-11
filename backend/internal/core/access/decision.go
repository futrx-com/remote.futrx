package access

import (
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/core/access/evaluator"
	"github.com/futrx-com/remote.futrx.com/internal/core/access/policy"
)

// Stable errors. Public errors never reveal which role or deny record caused a
// denial; the structured Decision carries that for logs and tests.
var (
	ErrDenied            = errors.New("permission denied")
	ErrActorRequired     = evaluator.ErrActorRequired
	ErrUnknownPermission = errors.New("unknown permission")
	ErrInvalidScope      = policy.ErrInvalidScope
	ErrInvalidEffect     = errors.New("invalid permission effect")
	ErrInvalidDefinition = policy.ErrInvalidDefinition
	ErrInvalidRole       = errors.New("invalid role")
	ErrRoleNotFound      = errors.New("role not found")
	ErrRoleInUse         = errors.New("role is bound to users")
	ErrUserNotRegistered = errors.New("user is not registered")
	ErrInvalidState      = policy.ErrInvalidState
	ErrAuditFailed       = errors.New("permission audit failed")
)

// Reason and Decision live in the pure evaluator; they are re-exported by
// vocabulary.go.
