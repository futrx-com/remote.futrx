package service

import (
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// Chat is the chat a file request came through, and the folder it works in.
type Chat struct {
	ID  string
	Cwd string
}

// Caller is who is asking: the signed-in user and whether they administer
// the server.
type Caller = coreaccess.Caller

// chatLookupError is a chat lookup failure classified under one of the
// feature's errors. It reads as the chat service's own message.
type chatLookupError struct {
	kind  error
	cause error
}

// Error returns the chat service's message.
func (e chatLookupError) Error() string {
	return e.cause.Error()
}

// Unwrap returns the feature error that classifies the failure, and the
// failure itself.
func (e chatLookupError) Unwrap() []error {
	return []error{e.kind, e.cause}
}

// classifyChatError files a chat lookup failure under the feature error that
// says how to answer it, keeping its message. Other errors are returned
// unchanged.
func classifyChatError(err error) error {
	var kind error
	switch {
	case errors.Is(err, coreaccess.ErrDenied), errors.Is(err, coreaccess.ErrActorRequired):
		kind = workspacefiles.ErrPermissionDenied
	case errors.Is(err, servicechat.ErrInvalidID),
		errors.Is(err, servicechat.ErrInvalidSearch),
		errors.Is(err, servicechat.ErrInvalidProvider),
		errors.Is(err, servicechat.ErrInvalidRewindTimestamp):
		kind = workspacefiles.ErrInvalidChat
	case errors.Is(err, servicechat.ErrNotFound):
		kind = workspacefiles.ErrChatNotFound
	case errors.Is(err, servicechat.ErrProjectMembershipRequired),
		errors.Is(err, servicechat.ErrProjectAccessDenied):
		kind = workspacefiles.ErrChatForbidden
	default:
		return err
	}
	return chatLookupError{kind: kind, cause: err}
}
