package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type deleteTestRepository struct {
	service.Repository
	meta    project.Meta
	deleted bool
}

func (repository *deleteTestRepository) Get(context.Context, project.ID) (project.Meta, error) {
	return repository.meta, nil
}

func (repository *deleteTestRepository) Delete(context.Context, project.ID) error {
	repository.deleted = true
	return nil
}

type deleteTestChatCleanup struct {
	projectID project.ID
	err       error
}

func (cleanup *deleteTestChatCleanup) DeleteProjectChats(_ context.Context, projectID project.ID) error {
	cleanup.projectID = projectID
	return cleanup.err
}

func TestDeleteRemovesAssociatedChats(t *testing.T) {
	repository := &deleteTestRepository{meta: project.Meta{ID: "deadbeef"}}
	chats := &deleteTestChatCleanup{}
	svc := service.New(
		repository,
		service.ContainerDependencies{},
		nil,
		nil,
		service.WithAuthorizer(allowAllAuthorizer{}),
		service.WithChatCleanup(chats),
	)

	if err := svc.Delete(context.Background(), repository.meta.ID); err != nil {
		t.Fatal(err)
	}
	if chats.projectID != repository.meta.ID {
		t.Fatalf("chat cleanup project = %q, want %q", chats.projectID, repository.meta.ID)
	}
	if !repository.deleted {
		t.Fatal("project record was not deleted after chat cleanup")
	}
}

func TestDeletePreservesProjectWhenChatCleanupFails(t *testing.T) {
	repository := &deleteTestRepository{meta: project.Meta{ID: "deadbeef"}}
	wantErr := errors.New("disk full")
	svc := service.New(
		repository,
		service.ContainerDependencies{},
		nil,
		nil,
		service.WithAuthorizer(allowAllAuthorizer{}),
		service.WithChatCleanup(&deleteTestChatCleanup{err: wantErr}),
	)

	err := svc.Delete(context.Background(), repository.meta.ID)
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "delete project chats") {
		t.Fatalf("Delete() error = %v, want wrapped chat cleanup error", err)
	}
	if repository.deleted {
		t.Fatal("project record was deleted after chat cleanup failed")
	}
}
