package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"errors"
	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"testing"
)

type denyCreation struct{ checks []coreaccess.Check }

func (a *denyCreation) Require(_ context.Context, check coreaccess.Check) error {
	a.checks = append(a.checks, check)
	return coreaccess.ErrDenied
}

func TestCreateAndForkAuthorizeBeforeSideEffects(t *testing.T) {
	for _, projectID := range []service.ProjectID{"", "project-one"} {
		for _, fork := range []bool{false, true} {
			a := &denyCreation{}
			// Unimplemented repository methods panic, so a denial must stop before
			// creation, event reads, native session forks or copied-event writes.
			repo := &forkRepository{source: service.Meta{ID: "abcd", ProjectID: projectID, Provider: chat.ProviderCodex}}
			s := service.New(repo, nil, nil, service.WithAuthorizer(a))
			var err error
			if fork {
				_, err = s.Fork(context.Background(), "abcd")
			} else {
				_, err = s.Create(context.Background(), service.CreateInput{ProjectID: projectID})
			}
			if !errors.Is(err, coreaccess.ErrDenied) {
				t.Fatalf("project=%q fork=%v: %v", projectID, fork, err)
			}
			expected := coreaccess.Check{Permission: chat.PermissionHostCreate, Scope: coreaccess.PlatformScope()}
			if projectID != "" {
				expected = coreaccess.Check{Permission: chat.PermissionProjectCreate, Scope: coreaccess.ProjectScope(string(projectID))}
			}
			if len(a.checks) != 1 || a.checks[0] != expected {
				t.Fatalf("checks=%v want=%v", a.checks, expected)
			}
			if repo.created.ID != "" || len(repo.copied) != 0 {
				t.Fatal("denied operation wrote data")
			}
		}
	}
}
func TestCreateWithoutAuthorizerFailsClosed(t *testing.T) {
	s := service.New(nil, nil, nil)
	if _, err := s.Create(context.Background(), service.CreateInput{}); !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("missing actor: %v", err)
	}
	ctx := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("user@example.com"))
	if _, err := s.Create(ctx, service.CreateInput{}); !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("missing authorizer: %v", err)
	}
}
