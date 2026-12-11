package service

import (
	"context"
	"errors"
	"fmt"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// projectChatCleanup adapts the chat service's persistence and run controls to
// the narrow cleanup contract owned by the project service.
type projectChatCleanup struct {
	chats  chatservice.Repository
	cancel func(context.Context, chatservice.ID) error
}

func (cleanup projectChatCleanup) DeleteProjectChats(
	ctx context.Context,
	projectID projectservice.ID,
) error {
	chats, err := cleanup.chats.List(ctx)
	if err != nil {
		return fmt.Errorf("list chats: %w", err)
	}

	var failures []error
	for _, chat := range chats {
		if chat.ProjectID != chatservice.ProjectID(projectID) {
			continue
		}
		if cleanup.cancel == nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: cancellation unavailable", chat.ID))
			continue
		}
		if err := cleanup.cancel(ctx, chat.ID); err != nil {
			failures = append(failures, fmt.Errorf("cancel chat %s: %w", chat.ID, err))
			continue
		}
		if err := cleanup.chats.Delete(ctx, chat.ID); err != nil {
			failures = append(failures, fmt.Errorf("delete chat %s: %w", chat.ID, err))
		}
	}
	return errors.Join(failures...)
}
