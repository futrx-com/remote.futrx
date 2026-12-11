package service

import (
	"context"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	servicepush "github.com/futrx-com/remote.futrx.com/internal/features/push/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	workspacehubservice "github.com/futrx-com/remote.futrx.com/internal/features/workspacehub/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type notifyingChatRepository struct {
	servicechat.Repository
	workspace *workspacehubservice.Hub
	running   func(servicechat.ID) bool
	// push receives every appended event so it can raise notifications for
	// the few that matter, and forgets a chat once it is deleted.
	push *servicepush.Service
}

type notifyingBranchRewinder struct {
	source servicechat.BranchRewinder
	chats  notifyingChatRepository
	runs   *runservice.Hub
}

func (r notifyingChatRepository) HistoryVersion(ctx context.Context, id servicechat.ID) (string, error) {
	if source, ok := r.Repository.(servicechat.HistoryVersionSource); ok {
		return source.HistoryVersion(ctx, id)
	}
	return "", nil
}

func (r notifyingBranchRewinder) RewindBranch(ctx context.Context, id servicechat.ID, before int64) error {
	if err := r.source.RewindBranch(ctx, id, before); err != nil {
		return err
	}
	r.chats.publishChat(ctx, id)
	r.runs.BroadcastTransient(id, servicechat.Event{Type: "system", Subtype: "history_reset"})
	return nil
}

func (r notifyingChatRepository) Create(ctx context.Context, meta servicechat.Meta) (servicechat.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

func (r notifyingChatRepository) Update(
	ctx context.Context,
	id servicechat.ID,
	fn func(*servicechat.Meta),
) (servicechat.Meta, error) {
	next, err := r.Repository.Update(ctx, id, fn)
	if err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(next))
	}
	return next, err
}

func (r notifyingChatRepository) Delete(ctx context.Context, id servicechat.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishChatDelete(id)
		r.push.ChatDeleted(id)
	}
	return err
}

func (r notifyingChatRepository) AppendEvent(
	ctx context.Context,
	id servicechat.ID,
	ev servicechat.Event,
) (servicechat.Event, error) {
	return r.appendEvent(ctx, id, ev, true)
}

func (r notifyingChatRepository) AppendCopiedEvent(
	ctx context.Context,
	id servicechat.ID,
	ev servicechat.Event,
) (servicechat.Event, error) {
	return r.appendEvent(ctx, id, ev, false)
}

func (r notifyingChatRepository) AppendStreamEvents(ctx context.Context, id servicechat.ID, events []servicechat.Event) error {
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
	id servicechat.ID,
	ev servicechat.Event,
	notify bool,
) (servicechat.Event, error) {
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
	id servicechat.ID,
	beforeT int64,
) ([]servicechat.Event, error) {
	events, err := r.Repository.TruncateEventsBefore(ctx, id, beforeT)
	if err == nil {
		r.publishChat(ctx, id)
	}
	return events, err
}

func (r notifyingChatRepository) publishChat(ctx context.Context, id servicechat.ID) {
	if meta, err := r.Repository.Get(ctx, id); err == nil {
		r.workspace.PublishChatUpsert(r.withRunning(meta))
	}
}

func (r notifyingChatRepository) withRunning(meta servicechat.Meta) servicechat.Meta {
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

func (r notifyingProjectRepository) Create(ctx context.Context, meta projectservice.Meta) (projectservice.Meta, error) {
	next, err := r.Repository.Create(ctx, meta)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

func (r notifyingProjectRepository) Update(
	ctx context.Context,
	id projectservice.ID,
	fn func(*projectservice.Meta),
) (projectservice.Meta, error) {
	next, err := r.Repository.Update(ctx, id, fn)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

func (r notifyingProjectRepository) SetStatus(
	ctx context.Context,
	id projectservice.ID,
	status projectservice.Status,
	errMsg string,
) (projectservice.Meta, error) {
	next, err := r.Repository.SetStatus(ctx, id, status, errMsg)
	if err == nil {
		r.workspace.PublishProjectUpsert(next)
	}
	return next, err
}

func (r notifyingProjectRepository) Delete(ctx context.Context, id projectservice.ID) error {
	err := r.Repository.Delete(ctx, id)
	if err == nil {
		r.workspace.PublishProjectDelete(id)
	}
	return err
}

// notifyingBranchForker publishes only after the branch transaction commits.
type notifyingBranchForker struct {
	source servicechat.BranchForker
	chats  notifyingChatRepository
}

func (r notifyingBranchForker) ForkChat(ctx context.Context, id servicechat.ID, meta servicechat.Meta, cutoff int64) (servicechat.Meta, error) {
	next, err := r.source.ForkChat(ctx, id, meta, cutoff)
	if err == nil {
		r.chats.workspace.PublishChatUpsert(r.chats.withRunning(next))
	}
	return next, err
}
