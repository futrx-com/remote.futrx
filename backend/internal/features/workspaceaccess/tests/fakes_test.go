package tests

import (
	"context"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/rbac"
)

const (
	adminEmail    = "admin@example.com"
	memberEmail   = "member@example.com"
	outsiderEmail = "outsider@example.com"
	strangerEmail = "stranger@example.com" // not a registered user

	projectID      = "beef"
	otherProjectID = "cafe"
)

// policyStore is an in-memory rbac.Repository: the policy the permission
// service loads at startup and mutates under its lock.
type policyStore struct {
	mu    sync.Mutex
	state rbac.State
}

func (s *policyStore) Load(context.Context) (rbac.State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Clone(), nil
}

func (s *policyStore) Mutate(_ context.Context, change func(rbac.State) (rbac.State, []rbac.AuditEvent, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, events, err := change(s.state.Clone())
	if err != nil || len(events) == 0 {
		return err
	}
	if err := next.ValidateStructure(); err != nil {
		return err
	}
	s.state = next.Clone()
	return nil
}

// directory knows one administrator and two other registered users.
type directory struct{}

func (directory) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == adminEmail, nil
}

func (directory) IsRegistered(_ context.Context, email string) (bool, error) {
	return email == adminEmail || email == memberEmail || email == outsiderEmail, nil
}

// membership puts memberEmail in projectID and nobody in any other project.
type membership struct{}

func (membership) HasAccess(_ context.Context, project, email string) (bool, error) {
	return project == projectID && email == memberEmail, nil
}

// recordingAuthorizer records every check and answers with a fixed error.
type recordingAuthorizer struct {
	checks []rbac.Check
	err    error
}

func (a *recordingAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	return a.err
}

// newPermissions builds the real permission service over the feature's
// definitions and the given stored policy, as the composition root does.
func newPermissions(t *testing.T, stored rbac.State) *rbac.Service {
	t.Helper()
	registry := rbac.MustRegistry(rbac.ManagementDefinitions(), service.PermissionDefinitions())
	permissions, err := rbac.NewService(context.Background(), registry, &policyStore{state: stored}, directory{}, membership{})
	if err != nil {
		t.Fatal(err)
	}
	return permissions
}

// as returns a context carrying email as the acting user.
func as(email string) context.Context {
	return rbac.ContextWithActor(context.Background(), rbac.UserActor(email))
}

// deny stores a deny of key for email at scope, made by the administrator.
func deny(t *testing.T, permissions *rbac.Service, email string, key rbac.Key, scope rbac.Scope) {
	t.Helper()
	if _, err := permissions.SetAssignment(as(adminEmail), rbac.AssignmentInput{
		UserEmail: email, Permission: key, Effect: rbac.Deny, Scope: scope,
	}); err != nil {
		t.Fatal(err)
	}
}
