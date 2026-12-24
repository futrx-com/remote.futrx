package chat

import "errors"

var (
	ErrTurnNotFound           = errors.New("chat turn not found")
	ErrInvalidID              = errors.New("invalid chat id")
	ErrInvalidProvider        = errors.New("invalid chat provider")
	ErrInvalidRewindTimestamp = errors.New("invalid rewind timestamp")
	ErrChatRunning            = errors.New("chat has an active run")
	ErrNotFound               = errors.New("chat not found")
	// ErrProjectNotFound is what a ProjectResolver reports for a project that
	// no longer exists. A chat outlives its project, so this is a state the
	// chat service has to answer rather than an error to propagate.
	ErrProjectNotFound           = errors.New("project not found")
	ErrTranscriptContentNotFound = errors.New("transcript content not found")
	ErrTranscriptUnavailable     = errors.New("transcript projection unavailable")
	// ErrProjectMembershipRequired refuses a chat in a project the caller is
	// not a member of.
	ErrProjectMembershipRequired = errors.New("not a member of this project")
	// ErrProjectAccessDenied refuses a chat whose project the caller is not a
	// member of.
	ErrProjectAccessDenied = errors.New("not a member of this chat's project")
	// ErrInvalidSearchCursor refuses a cross-chat search cursor that is not
	// "<t>:<chatId>:<startSeq>".
	ErrInvalidSearchCursor = errors.New("invalid search cursor")
	// ErrInvalidSearch refuses a search query longer than 512 characters.
	ErrInvalidSearch = errors.New("search query must contain at most 512 characters")
	// ErrInvalidWorkspaceSearch refuses an unknown sort, date field, or facet.
	ErrInvalidWorkspaceSearch = errors.New("invalid workspace search selection")
)
