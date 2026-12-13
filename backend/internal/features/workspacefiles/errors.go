package workspacefiles

import "errors"

// Opening and downloading files.
var (
	ErrInvalidPath      = errors.New("invalid path")
	ErrFileNotFound     = errors.New("file not found")
	ErrUnsupportedMedia = errors.New("file type cannot be opened in browser")
	ErrNotRegularFile   = errors.New("not a regular file")
)

// Resolving a path a chat names to a file in its workspace.
var (
	ErrWorkspaceUnavailable = errors.New("chat workspace is unavailable")
	ErrPathRequired         = errors.New("path is required")
	ErrPathNotAbsolute      = errors.New("path must be absolute")
	ErrPathEscapesWorkspace = errors.New("path escapes workspace")
	ErrPathOutsideWorkspace = errors.New("path is outside this chat workspace")
)

// The files gate. ErrChatNotFound also classifies a chat that cannot be
// looked up.
var (
	ErrFilesUnavailable = errors.New("workspace unavailable")
	ErrAccessDenied     = errors.New("workspace access denied")
	ErrChatNotFound     = errors.New("chat not found")
)

// Classes of chat lookup failures. The error keeps the chat service's
// message; these say how to answer it.
var (
	ErrInvalidChat      = errors.New("invalid chat request")
	ErrChatForbidden    = errors.New("chat forbidden")
	ErrPermissionDenied = errors.New("permission denied")
)

// Finishing an upload.
var (
	ErrUploadChatRequired     = errors.New("upload metadata missing chatId")
	ErrUploadFilenameRequired = errors.New("upload metadata missing filename")
	ErrInvalidFilename        = errors.New("invalid filename")
	ErrUploadExists           = errors.New("destination exists")
)
