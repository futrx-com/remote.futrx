package service

import (
	"context"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
)

type notifyingChatRepository struct {
	chatservice.Repository
	workspace *workspacehubservice.Hub
	running   func(chatservice.ID) bool
	// push receives every appended event so it can raise notifications for
	// the few that matter, and forgets a chat once it is deleted.
	push *servicepush.Service
}

type notifyingBranchRewinder struct {
	source chatservice.BranchRewinder
	chats  notifyingChatRepository
	runs   *runservice.Hub
}

func (r notifyingChatRepository) HistoryVersion(ctx context.Context, id chatservice.ID) (string, error) {
	if source, ok := r.Repository.(chatservice.HistoryVersionSource); ok {
		return source.HistoryVersion(ctx, id)
	}
	return "", nil
}

func (r notifyingBranchRewinder) RewindBranch(ctx context.Context, id chatservice.ID, before int64) error {
	if err := r.source.RewindBranch(ctx, id, before); err != nil {
		return err
	}
	r.chats.publishChat(ctx, id)
	r.runs.BroadcastTransient(id, chatservice.Event{Type: "system", Subtype: "history_reset"})
	return nil
}

func (r notifyingChatRepository) Create(ctx context.Context, meta chatservice.Meta) (chatservice.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

func (r notifyingChatRepository) Update(
	ctx context.Context,
	id chatservice.ID,
	fn func(*chatservice.Meta),
) (chatservice.Meta, error) {
	next, err := r.Repository.Update(ctx, id, fn)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

func (r notifyingChatRepository) Delete(ctx context.Context, id chatservice.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishChatDelete(id)
		r.push.ChatDeleted(id)
	}
	return err
}

func (r notifyingChatRepository) AppendEvent(
	ctx context.Context,
	id chatservice.ID,
	ev chatservice.Event,
) (chatservice.Event, error) {
	return r.appendEvent(ctx, id, ev, true)
}

func (r notifyingChatRepository) AppendCopiedEvent(
	ctx context.Context,
	id chatservice.ID,
	ev chatservice.Event,
) (chatservice.Event, error) {
	return r.appendEvent(ctx, id, ev, false)
}

func (r notifyingChatRepository) AppendStreamEvents(ctx context.Context, id chatservice.ID, events []chatservice.Event) error {
	if err := r.Repository.AppendStreamEvents(ctx, id, events); err != nil {
		return err
	}
	for _, ev := range events {
		r.push.ChatEvent(id, ev)
	}
	return nil
}

func (r notifyingChatRepository) appendEvent(
	ctx context.Context,
	id chatservice.ID,
	ev chatservice.Event,
	notify bool,
) (chatservice.Event, error) {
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

func (r notifyingChatRepository) TruncateEventsBefore(
	ctx context.Context,
	id chatservice.ID,
	beforeT int64,
) ([]chatservice.Event, error) {
	events, err := r.Repository.TruncateEventsBefore(ctx, id, beforeT)
	if err == nil {
		r.publishChat(ctx, id)
	}
	return events, err
}

func (r notifyingChatRepository) publishChat(ctx context.Context, id chatservice.ID) {
	if meta, err := r.Repository.Get(ctx, id); err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(meta))
	}
}

func (r notifyingChatRepository) withRunning(meta chatservice.Meta) chatservice.Meta {
	if r.running != nil {
		meta.Running = r.running(meta.ID)
	}
	return meta
}

func eventUpdatesWorkspace(eventType string) bool {
	return eventType == "user" || eventType == "complete" || eventType == "error"
}

type notifyingProjectRepository struct {
	projectservice.Repository
	workspace *workspacehubservice.Hub
}

func (r notifyingProjectRepository) Create(ctx context.Context, meta project.Meta) (project.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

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

func (r notifyingProjectRepository) Delete(ctx context.Context, id project.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishProjectDelete(id)
	}
	return err
}

// notifyingBranchForker publishes only after the branch transaction commits.
type notifyingBranchForker struct {
	source chatservice.BranchForker
	chats  notifyingChatRepository
}

func (r notifyingBranchForker) ForkChat(ctx context.Context, id chatservice.ID, meta chatservice.Meta, cutoff int64) (chatservice.Meta, error) {
	next, err := r.source.ForkChat(ctx, id, meta, cutoff)
	if err == nil {
		r.chats.workspace.PublishChatUpsert(r.chats.withRunning(next))
	}
	return next, err
}
