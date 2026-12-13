package app

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

// notifyingChatRepository is the chat repository every service writes through.
// After each successful write it tells the workspace hub, so open sidebars
// update, and hands events to push, which raises the notifications that
// matter.
type notifyingChatRepository struct {
	chatservice.Repository
	workspace *workspacehubservice.Hub
	running   func(chat.ID) bool
	// push receives every appended event so it can raise notifications for
	// the few that matter, and forgets a chat once it is deleted.
	push *pushservice.Service
}

// notifyingBranchRewinder rewinds a chat branch, then republishes the chat and
// tells its live viewers that the history was reset.
type notifyingBranchRewinder struct {
	source chatservice.BranchRewinder
	chats  notifyingChatRepository
	runs   *runservice.Hub
}

// notifyingProjectRepository is the project repository the project service
// writes through. After each successful write it tells the workspace hub, so
// open sidebars update.
type notifyingProjectRepository struct {
	projectservice.Repository
	workspace *workspacehubservice.Hub
}

// notifyingBranchForker publishes only after the branch transaction commits.
type notifyingBranchForker struct {
	source chatservice.BranchForker
	chats  notifyingChatRepository
}

// HistoryVersion returns the stored history's version when the repository
// tracks one, and "" otherwise.
func (r notifyingChatRepository) HistoryVersion(ctx context.Context, id chat.ID) (string, error) {
	if source, ok := r.Repository.(chatservice.HistoryVersionSource); ok {
		return source.HistoryVersion(ctx, id)
	}
	return "", nil
}

// RewindBranch drops the branch's events from before on, then republishes the
// chat and broadcasts a history_reset event to its viewers.
func (r notifyingBranchRewinder) RewindBranch(ctx context.Context, id chat.ID, before int64) error {
	if err := r.source.RewindBranch(ctx, id, before); err != nil {
		return err
	}
	r.chats.publishChat(ctx, id)
	r.runs.BroadcastTransient(id, chat.Event{Type: "system", Subtype: "history_reset"})
	return nil
}

// Create stores a new chat and publishes it to the workspace.
func (r notifyingChatRepository) Create(ctx context.Context, meta chat.Meta) (chat.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

// Update changes a chat's metadata through fn and publishes the result.
func (r notifyingChatRepository) Update(
	ctx context.Context,
	id chat.ID,
	fn func(*chat.Meta),
) (chat.Meta, error) {
	next, err := r.Repository.Update(ctx, id, fn)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

// Delete removes a chat, unpublishes it, and lets push forget it.
func (r notifyingChatRepository) Delete(ctx context.Context, id chat.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishChatDelete(id)
		r.push.ChatDeleted(id)
	}
	return err
}

// AppendEvent stores an event, republishes the chat when the event changes how
// the sidebar shows it, and hands it to push.
func (r notifyingChatRepository) AppendEvent(
	ctx context.Context,
	id chat.ID,
	ev chat.Event,
) (chat.Event, error) {
	return r.appendEvent(ctx, id, ev, true)
}

// AppendCopiedEvent stores a historical event, such as one a fork carries
// over. It republishes like AppendEvent but raises no notification, since the
// event is not new activity.
func (r notifyingChatRepository) AppendCopiedEvent(
	ctx context.Context,
	id chat.ID,
	ev chat.Event,
) (chat.Event, error) {
	return r.appendEvent(ctx, id, ev, false)
}

// AppendStreamEvents stores a batch of streamed events and hands each to push.
func (r notifyingChatRepository) AppendStreamEvents(ctx context.Context, id chat.ID, events []chat.Event) error {
	if err := r.Repository.AppendStreamEvents(ctx, id, events); err != nil {
		return err
	}
	for _, ev := range events {
		r.push.ChatEvent(id, ev)
	}
	return nil
}

// appendEvent stores ev, republishes the chat for the event types the sidebar
// shows, and hands the stored event to push when notify is set.
func (r notifyingChatRepository) appendEvent(
	ctx context.Context,
	id chat.ID,
	ev chat.Event,
	notify bool,
) (chat.Event, error) {
	next, err := r.Repository.AppendEvent(ctx, id, ev)
	if err != nil {
		return next, err
	}
	if eventUpdatesWorkspace(next.Type) {
		r.publishChat(ctx, id)
	}
	if notify {
		r.push.ChatEvent(id, next)
	}
	return next, nil
}

// TruncateEventsBefore drops the events before beforeT and republishes the
// chat.
func (r notifyingChatRepository) TruncateEventsBefore(
	ctx context.Context,
	id chat.ID,
	beforeT int64,
) ([]chat.Event, error) {
	events, err := r.Repository.TruncateEventsBefore(ctx, id, beforeT)
	if err == nil {
		r.publishChat(ctx, id)
	}
	return events, err
}

// publishChat reads the chat's current metadata and publishes it to the
// workspace, with whether it is running. A chat that cannot be read is left
// as it was.
func (r notifyingChatRepository) publishChat(ctx context.Context, id chat.ID) {
	if meta, err := r.Repository.Get(ctx, id); err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(meta))
	}
}

// withRunning returns meta with Running set from the run hub.
func (r notifyingChatRepository) withRunning(meta chat.Meta) chat.Meta {
	if r.running != nil {
		meta.Running = r.running(meta.ID)
	}
	return meta
}

// eventUpdatesWorkspace reports whether an event of eventType changes how the
// sidebar shows its chat: a new prompt, a finished turn, or an error.
func eventUpdatesWorkspace(eventType string) bool {
	return eventType == "user" || eventType == "complete" || eventType == "error"
}

// Create stores a new project and publishes it to the workspace.
func (r notifyingProjectRepository) Create(ctx context.Context, meta project.Meta) (project.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

// Update changes a project through fn and publishes the result.
func (r notifyingProjectRepository) Update(
	ctx context.Context,
	id project.ID,
	fn func(*project.Meta),
) (project.Meta, error) {
	next, err := r.Repository.Update(ctx, id, fn)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

// SetStatus records a project's container status, with errMsg for a failure,
// and publishes the result.
func (r notifyingProjectRepository) SetStatus(
	ctx context.Context,
	id project.ID,
	status project.Status,
	errMsg string,
) (project.Meta, error) {
	next, err := r.Repository.SetStatus(ctx, id, status, errMsg)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

// Delete removes a project and unpublishes it.
func (r notifyingProjectRepository) Delete(ctx context.Context, id project.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishProjectDelete(id)
	}
	return err
}

// ForkChat copies chat id up to cutoff into a new chat described by meta, and
// publishes the new chat once the fork has committed.
func (r notifyingBranchForker) ForkChat(ctx context.Context, id chat.ID, meta chat.Meta, cutoff int64) (chat.Meta, error) {
	next, err := r.source.ForkChat(ctx, id, meta, cutoff)
	if err == nil {
		r.chats.workspace.PublishChatUpsert(r.chats.withRunning(next))
	}
	return next, err
}
