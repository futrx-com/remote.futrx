package service

import (
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/previewaccess"
)

// accessError is a workspace policy refusal marked with
// previewaccess.ErrWorkspaceDenied.
type accessError struct {
	err error
}

// classifyAccessError marks a refusal by the workspace access policy with
// previewaccess.ErrWorkspaceDenied, keeping its message. Other errors are
// returned unchanged.
func classifyAccessError(err error) error {
	if errors.Is(err, coreaccess.ErrDenied) || errors.Is(err, coreaccess.ErrActorRequired) {
		return accessError{err: err}
	}
	return err
}

// Error returns the policy's message.
func (e accessError) Error() string { return e.err.Error() }

// Unwrap exposes both the policy error and the feature error marking it.
func (e accessError) Unwrap() []error { return []error{e.err, previewaccess.ErrWorkspaceDenied} }
