package main

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	pushservice "github.com/futrx-com/remote.futrx.com/internal/modules/push/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

const systemCallerProjectID = project.ID("beefcafe")

// systemCallerRepository is a one-project repository that records status
// transitions, so a test can see whether Start ran.
type systemCallerRepository struct {
	projectservice.Repository
	status project.Status
}

func (r *systemCallerRepository) Get(_ context.Context, id project.ID) (project.Meta, error) {
	if id != systemCallerProjectID {
		return project.Meta{}, project.ErrNotFound
	}
	return project.Meta{ID: id, Slug: "alpha", Status: r.status}, nil
}

func (r *systemCallerRepository) SetStatus(
	_ context.Context, id project.ID, status project.Status, _ string,
) (project.Meta, error) {
	r.status = status
	return project.Meta{ID: id, Slug: "alpha", Status: status}, nil
}

func (r *systemCallerRepository) Update(
	ctx context.Context, id project.ID, mutate func(*project.Meta),
) (project.Meta, error) {
	m, err := r.Get(ctx, id)
	if err != nil {
		return project.Meta{}, err
	}
	mutate(&m)
	r.status = m.Status
	return m, nil
}

// realAuthorizerProjects builds the project service with the production
// registry and a real permission service, and denies "member@example.com"
// lifecycle and access management with explicit assignments.
func realAuthorizerProjects(t *testing.T) (*projectservice.Service, *systemCallerRepository) {
	t.Helper()
	store, err := coreaccess.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	access := &cleanupProjectAccess{members: map[project.ID][]string{
		systemCallerProjectID: {"member@example.com"},
	}}
	permissions, err := newPermissions(context.Background(), store, newTestPermissionIdentity(), access)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []coreaccess.Key{
		project.PermissionLifecycleManage, project.PermissionAccessManage,
	} {
		if _, err := permissions.SetAssignment(actorContext("admin@example.com"), coreaccess.AssignmentInput{
			UserEmail: "member@example.com", Permission: key, Effect: coreaccess.Deny,
			Scope: coreaccess.ProjectScope(string(systemCallerProjectID)),
		}); err != nil {
			t.Fatal(err)
		}
	}
	repo := &systemCallerRepository{status: project.StatusStopped}
	projects := projectservice.New(
		repo, projectservice.ContainerDependencies{}, nil, access,
		projectservice.WithAuthorizer(permissions),
	)
	return projects, repo
}

// Trusted internal callers must keep working from contexts that carry no
// authenticated actor, even for a user who is explicitly denied the
// permission: their work is not the user's explicit lifecycle action.
func TestTrustedInternalCallersStartProjectsWithoutAnActor(t *testing.T) {
	t.Run("agent runs", func(t *testing.T) {
		projects, repo := realAuthorizerProjects(t)
		meta, err := harnessProjectResolver{projects: projects}.Start(context.Background(), harnessservice.ProjectID(systemCallerProjectID))
		if err != nil || meta.Status != harnessservice.ProjectStatus(project.StatusRunning) {
			t.Fatalf("Start() = %+v, %v; want a running project", meta, err)
		}
		if repo.status != project.StatusRunning {
			t.Fatalf("status = %q, want running", repo.status)
		}
	})
	t.Run("installed applications", func(t *testing.T) {
		projects, repo := realAuthorizerProjects(t)
		if err := (projectContainersAdapter{projects: projects}).EnsureRunning(context.Background(), string(systemCallerProjectID)); err != nil {
			t.Fatalf("EnsureRunning() error = %v", err)
		}
		if repo.status != project.StatusRunning {
			t.Fatalf("status = %q, want running", repo.status)
		}
	})
}

func TestTheSameProjectRefusesAnActorlessOrDeniedDirectCaller(t *testing.T) {
	projects, repo := realAuthorizerProjects(t)

	if _, err := projects.Start(context.Background(), systemCallerProjectID); !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("Start() without an actor error = %v, want ErrActorRequired", err)
	}
	if _, err := projects.Start(actorContext("member@example.com"), systemCallerProjectID); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("Start() by the denied member error = %v, want ErrDenied", err)
	}
	if repo.status != project.StatusStopped {
		t.Fatalf("status = %q, want the project untouched", repo.status)
	}
}

func TestNotificationAudienceReadsMembersWithoutAnActor(t *testing.T) {
	projects, _ := realAuthorizerProjects(t)
	pushService, sender := newPushWithDevice(t, "member@example.com")
	pushService.SetChatSources(pushservice.ChatSources{
		Chats:   &chatRepoStub{meta: chat.Meta{ID: "abcdef12", ProjectID: chat.ProjectID(systemCallerProjectID)}},
		Members: projects,
		Users:   registeredUsers{{Email: "member@example.com", Role: ""}},
	})

	pushService.ChatEvent("abcdef12", chat.Event{Type: "complete"})
	pushService.Wait()
	if sent := sender.captured(); len(sent) != 1 || sent[0].ChatID != "abcdef12" {
		t.Fatalf("notifications = %+v, want one to the member even though they are denied access management", sent)
	}
}

type registeredUsers []user.User

func (u registeredUsers) List(context.Context) ([]user.User, error) { return u, nil }

// Removing a user must revoke their project access even when the removing
// context carries no actor or an actor without access-management rights.
func TestUserRemovalRevokesProjectAccessRegardlessOfTheCallersPermissions(t *testing.T) {
	access := &cleanupProjectAccess{members: map[project.ID][]string{
		systemCallerProjectID: {"member@example.com", "other@example.com"},
	}}
	repo := cleanupProjectRepository{projects: []project.Meta{{ID: systemCallerProjectID}}}
	projects := projectservice.New(
		repo, projectservice.ContainerDependencies{}, nil, access,
		projectservice.WithAuthorizer(denyEverythingAuthorizer{}),
	)

	for name, ctx := range map[string]context.Context{
		"no actor":            context.Background(),
		"a denied human":      actorContext("member@example.com"),
		"the removing member": actorContext("other@example.com"),
	} {
		t.Run(name, func(t *testing.T) {
			access.members[systemCallerProjectID] = []string{"member@example.com", "other@example.com"}
			if err := (userservice.AccountCleanup{Projects: projects}).CleanupRemovedUser(ctx, "member@example.com"); err != nil {
				t.Fatalf("CleanupRemovedUser() error = %v", err)
			}
			if got := access.members[systemCallerProjectID]; len(got) != 1 || got[0] != "other@example.com" {
				t.Fatalf("members = %v, want only other@example.com", got)
			}
		})
	}
}

// denyEverythingAuthorizer denies every human caller and admits only the
// explicit system actor, like an evaluator with no matching policy.
type denyEverythingAuthorizer struct{}

func (denyEverythingAuthorizer) Require(ctx context.Context, _ coreaccess.Check) error {
	if actor, ok := coreaccess.ActorFromContext(ctx); ok && actor.IsSystem() {
		return nil
	}
	return coreaccess.ErrDenied
}
