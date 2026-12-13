package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// projectChatCleanup adapts the chat service's persistence and run controls to
// the narrow cleanup contract owned by the project service.
type projectChatCleanup struct {
	chats  chatservice.Repository
	cancel func(context.Context, chat.ID) error
}

// DeleteProjectChats cancels the run of and deletes every chat in the
// project. It carries on past a chat that fails and reports every failure.
func (cleanup projectChatCleanup) DeleteProjectChats(
	ctx context.Context,
	projectID project.ID,
) error {
	chats, err := cleanup.chats.List(ctx)
	if err != nil {
		return fmt.Errorf("list chats: %w", err)
	}

	var failures []error
	for _, meta := range chats {
		if meta.ProjectID != chat.ProjectID(projectID) {
			continue
		}
		if cleanup.cancel == nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: cancellation unavailable", meta.ID))
			continue
		}
		if err := cleanup.cancel(ctx, meta.ID); err != nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: %w", meta.ID, err))
			continue
		}
		if err := cleanup.chats.Delete(ctx, meta.ID); err != nil {
			failures = append(failures, fmt.Errorf("delete chat %s: %w", meta.ID, err))
		}
	}
	return errors.Join(failures...)
}
