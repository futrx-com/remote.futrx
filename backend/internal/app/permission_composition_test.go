package app

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type permissionTestIdentity struct {
	admins     map[string]bool
	registered map[string]bool
}

func (i permissionTestIdentity) IsAdmin(_ context.Context, email string) (bool, error) {
	return i.admins[email], nil
}

func (i permissionTestIdentity) IsRegistered(_ context.Context, email string) (bool, error) {
	return i.registered[email] || i.admins[email], nil
}

func newTestPermissionIdentity() permissionTestIdentity {
	return permissionTestIdentity{
		admins:     map[string]bool{"admin@example.com": true},
		registered: map[string]bool{"member@example.com": true, "other@example.com": true},
	}
}

func actorContext(email string) context.Context {
	return coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor(email))
}

// newPermissions builds a permission service the way the composition root does,
// from the production catalog, with a membership adapter over access.
func newPermissions(
	ctx context.Context,
	repo coreaccess.Repository,
	identity coreaccess.IdentityDirectory,
	access projectservice.AccessRepository,
) (*coreaccess.Service, error) {
	registry, err := coreaccess.NewRegistry(
		coreaccess.ManagementDefinitions(),
		projectservice.PermissionDefinitions(),
	)
	if err != nil {
		return nil, err
	}
	return coreaccess.NewService(ctx, registry, repo, identity, testMembership{access: access})
}

type testMembership struct {
	access projectservice.AccessRepository
}

func (m testMembership) HasAccess(ctx context.Context, projectID string, email string) (bool, error) {
	if m.access == nil {
		return false, nil
	}
	return m.access.Has(ctx, project.ID(projectID), coreaccess.NormalizeEmail(email))
}

func TestPermissionPolicySurvivesRestartWithIdenticalDecisions(t *testing.T) {
	dataDir := t.TempDir()
	identity := newTestPermissionIdentity()
	build := func() *coreaccess.Service {
		store, err := coreaccess.NewFileStore(dataDir)
		if err != nil {
			t.Fatal(err)
		}
		service, err := newPermissions(context.Background(), store, identity, nil)
		if err != nil {
			t.Fatal(err)
		}
		return service
	}
	check := coreaccess.Check{
		Permission: coreaccess.PermissionRolesManage,
		Scope:      coreaccess.PlatformScope(),
	}

	first := build()
	if _, err := first.SetAssignment(actorContext("admin@example.com"), coreaccess.AssignmentInput{
		UserEmail: "member@example.com", Permission: coreaccess.PermissionRolesManage,
		Effect: coreaccess.Allow, Scope: coreaccess.PlatformScope(),
	}); err != nil {
		t.Fatal(err)
	}
	decide := func(service *coreaccess.Service, email string) coreaccess.Decision {
		decision, err := service.Evaluate(actorContext(email), check)
		if err != nil {
			t.Fatal(err)
		}
		return decision
	}
	before := []coreaccess.Decision{decide(first, "member@example.com"), decide(first, "other@example.com")}

	second := build()
	after := []coreaccess.Decision{decide(second, "member@example.com"), decide(second, "other@example.com")}
	if before[0] != after[0] || before[1] != after[1] {
		t.Fatalf("decisions changed across a restart: before %+v, after %+v", before, after)
	}
	if !after[0].Allowed || after[1].Allowed {
		t.Fatalf("decisions after restart = %+v, want member allowed and other denied", after)
	}
}

func TestUserRemovalCleanupRemovesPermissionAssignmentsAndBindings(t *testing.T) {
	store, err := coreaccess.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service, err := newPermissions(context.Background(), store, newTestPermissionIdentity(), nil)
	if err != nil {
		t.Fatal(err)
	}
	admin := actorContext("admin@example.com")
	for _, email := range []string{"member@example.com", "other@example.com"} {
		if _, err := service.SetAssignment(admin, coreaccess.AssignmentInput{
			UserEmail: email, Permission: coreaccess.PermissionRolesManage,
			Effect: coreaccess.Allow, Scope: coreaccess.PlatformScope(),
		}); err != nil {
			t.Fatal(err)
		}
	}
	role, err := service.CreateRole(admin, coreaccess.RoleInput{
		Name:  "Role managers",
		Rules: []coreaccess.RoleRule{{Permission: coreaccess.PermissionRolesManage, Effect: coreaccess.Allow}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.BindRole(admin, coreaccess.BindingInput{
		RoleID: role.ID, UserEmail: "member@example.com", Scope: coreaccess.PlatformScope(),
	}); err != nil {
		t.Fatal(err)
	}

	cleanup := userRemovalCleanup{permissions: service}
	if err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com"); err != nil {
		t.Fatalf("second cleanup error = %v, want idempotent", err)
	}

	state, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Bindings) != 0 || len(state.Roles) != 1 {
		t.Fatalf("bindings = %d, roles = %d; want 0 bindings and the role kept", len(state.Bindings), len(state.Roles))
	}
	if len(state.Assignments) != 1 || state.Assignments[0].UserEmail != "other@example.com" {
		t.Fatalf("assignments = %#v, want only other@example.com's", state.Assignments)
	}
}

type failingPermissionCleanup struct{ err error }

func (f failingPermissionCleanup) RemoveUserPolicy(context.Context, string) error { return f.err }

func TestUserRemovalCleanupReportsPermissionFailuresWithoutSkippingTheRest(t *testing.T) {
	sessionRegistry := &cleanupSecurityStateStub{emails: map[string]bool{"member@example.com": true}}
	cleanup := userRemovalCleanup{
		permissions:     failingPermissionCleanup{err: errors.New("audit disk full")},
		sessionRegistry: sessionRegistry,
	}

	err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com")
	if err == nil {
		t.Fatal("expected the permission cleanup failure to surface so the removal can be retried")
	}
	if sessionRegistry.emails["member@example.com"] {
		t.Fatal("remaining cleanup was skipped after the permission cleanup failed")
	}
}
