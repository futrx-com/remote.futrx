package main

import (
	"context"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/modules/push/service"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

type cleanupProjectRepository struct {
	projectservice.Repository
	projects []project.Meta
}

func (r cleanupProjectRepository) List(context.Context) ([]project.Meta, error) {
	return append([]project.Meta(nil), r.projects...), nil
}

func (r cleanupProjectRepository) Get(_ context.Context, id project.ID) (project.Meta, error) {
	for _, project := range r.projects {
		if project.ID == id {
			return project, nil
		}
	}
	return project.Meta{}, project.ErrNotFound
}

type cleanupProjectAccess struct {
	projectservice.AccessRepository
	members map[project.ID][]string
}

func (a *cleanupProjectAccess) List(_ context.Context, projectID project.ID) ([]string, error) {
	return append([]string(nil), a.members[projectID]...), nil
}

func (a *cleanupProjectAccess) Remove(_ context.Context, projectID project.ID, email string) error {
	kept := a.members[projectID][:0]
	for _, member := range a.members[projectID] {
		if member != email {
			kept = append(kept, member)
		}
	}
	a.members[projectID] = kept
	return nil
}

func TestUserRemovalCleanupRevokesProjectAccessAndPushDevices(t *testing.T) {
	projects := []project.Meta{{ID: "beefcafe"}, {ID: "deadbeef"}}
	access := &cleanupProjectAccess{members: map[project.ID][]string{
		"beefcafe": {"member@example.com", "other@example.com"},
		"deadbeef": {"member@example.com"},
	}}
	projectService := projectservice.New(
		cleanupProjectRepository{projects: projects},
		projectservice.ContainerDependencies{},
		nil,
		access,
	)
	pushRepo := &pushRepoStub{rows: map[string][]push.Subscription{
		"member@example.com": {{Endpoint: "https://push.example.com/device"}},
	}}
	cleanup := userservice.AccountCleanup{
		Projects: projectService,
		// Push is switched off here (no sender): removal still goes through
		// the push service and reaches the stored devices.
		Subscriptions: pushservice.New(pushRepo, nil),
	}

	if err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com"); err != nil {
		t.Fatal(err)
	}
	for projectID, members := range access.members {
		for _, member := range members {
			if member == "member@example.com" {
				t.Fatalf("member still has access to project %s", projectID)
			}
		}
	}
	if subscriptions, _ := pushRepo.List(context.Background(), "member@example.com"); len(subscriptions) != 0 {
		t.Fatalf("push subscriptions survived user removal: %+v", subscriptions)
	}
}
