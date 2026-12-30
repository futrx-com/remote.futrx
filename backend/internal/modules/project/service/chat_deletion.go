package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// ProjectChats lists conversations and removes them by ID.
type ProjectChats interface {
	List(context.Context) ([]chat.Meta, error)
	Delete(context.Context, chat.ID) error
}

// ChatDeletion cancels active runs before removing a project's chats.
type ChatDeletion struct {
	Chats  ProjectChats
	Cancel func(context.Context, chat.ID) error
}

// ChatStores applies project deletion to every independent conversation store.
type ChatStores []ChatDeletion

// DeleteProjectChats attempts every store even when one reports an error.
func (stores ChatStores) DeleteProjectChats(ctx context.Context, id project.ID) error {
	var failures []error
	for _, store := range stores {
		failures = append(failures, store.DeleteProjectChats(ctx, id))
	}
	return errors.Join(failures...)
}

// DeleteProjectChats cancels the run of and deletes every chat in the
// project. It carries on past a chat that fails and reports every failure.
func (cleanup ChatDeletion) DeleteProjectChats(
	ctx context.Context,
	projectID project.ID,
) error {
	chats, err := cleanup.Chats.List(ctx)
	if err != nil {
		return fmt.Errorf("list chats: %w", err)
	}

	var failures []error
	for _, meta := range chats {
		if meta.ProjectID != chat.ProjectID(projectID) {
			continue
		}
		if cleanup.Cancel == nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: cancellation unavailable", meta.ID))
			continue
		}
		if err := cleanup.Cancel(ctx, meta.ID); err != nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: %w", meta.ID, err))
			continue
		}
		if err := cleanup.Chats.Delete(ctx, meta.ID); err != nil {
			failures = append(failures, fmt.Errorf("delete chat %s: %w", meta.ID, err))
		}
	}
	return errors.Join(failures...)
}
