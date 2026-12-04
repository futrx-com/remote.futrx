package chat

import "context"

type Repository interface {
	StreamEventAppender
	List(ctx context.Context) ([]Meta, error)
	Create(ctx context.Context, meta Meta) (Meta, error)
	Get(ctx context.Context, id ID) (Meta, error)
	Update(ctx context.Context, id ID, fn func(*Meta)) (Meta, error)
	Delete(ctx context.Context, id ID) error

	ReadEvents(ctx context.Context, id ID) ([]Event, error)
	ReadEventsPage(ctx context.Context, id ID, query EventPageQuery) (EventPage, error)
	ReadEventsAfter(ctx context.Context, id ID, afterSeq int64) ([]Event, error)
	AppendEvent(ctx context.Context, id ID, ev Event) (Event, error)
	TruncateEventsBefore(ctx context.Context, id ID, beforeT int64) ([]Event, error)
}

// AppendStreamEvents commits a batch of text or reasoning deltas atomically
// and fills their sequence numbers in place. Callers publish only on success.
type StreamEventAppender interface {
	AppendStreamEvents(context.Context, ID, []Event) error
}

// TranscriptEventSource exposes storage-order events without making the
// repository responsible for transcript projection policy.
type TranscriptEventSource interface {
	ScanEvents(ctx context.Context, id ID, visit func(Event)) error
}

// TranscriptEventWindowSource can select the small, contiguous event window
// needed to project one transcript page. Implementations may use a derived
// index; the append-only event stream remains authoritative.
type TranscriptEventWindowSource interface {
	ReadTranscriptEventWindow(
		ctx context.Context,
		id ID,
		beforeSeq int64,
		turnLimit int,
	) (TranscriptEventWindow, error)
}

// TranscriptReader reads bounded display pages and large content fields from
// saved events. Implementations may use indexed event grouping to select items.
type TranscriptReader interface {
	ReadTranscriptPage(ctx context.Context, id ID, query TranscriptPageQuery) (TranscriptPage, error)
	ReadTranscriptContent(
		ctx context.Context,
		id ID,
		contentID string,
		afterBytes int64,
		limitBytes int,
	) (TranscriptContentPage, error)
}

// CopiedEventAppender persists historical events without treating them as new
// user-visible activity. Fork uses this port while ordinary producers append
// through Repository.
type CopiedEventAppender interface {
	AppendCopiedEvent(ctx context.Context, id ID, event Event) (Event, error)
}

// ProjectResolver answers where a project's workspace lives. It reports
// ErrProjectNotFound when the project is gone, which callers distinguish from a
// workspace that could not be read.
type ProjectResolver interface {
	WorkspaceForProject(ctx context.Context, id ProjectID) (string, error)
}

type TmuxResolver interface {
	ValidName(name string) bool
	Cwd(ctx context.Context, session string) (string, error)
}

type RunController interface {
	IsRunning(id ID) bool
	Cancel(ctx context.Context, id ID) error
}
