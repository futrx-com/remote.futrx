package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	"github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

var (
	admin  = coreaccess.Caller{Email: "owner@example.com", IsAdmin: true}
	member = coreaccess.Caller{Email: "member@example.com"}
)

func TestRemoveCleansIdentityResourcesBeforeDeletingTheUser(t *testing.T) {
	repo := newMemoryRepository(service.User{Email: "member@example.com", Role: ""})
	cleanup := &removalCleanup{}
	users := service.New(repo, service.WithRemovalCleanup(cleanup))

	if err := users.Remove(context.Background(), admin, " Member@Example.COM "); err != nil {
		t.Fatal(err)
	}
	if len(cleanup.emails) != 1 || cleanup.emails[0] != "member@example.com" {
		t.Fatalf("cleanup emails = %v", cleanup.emails)
	}
	if len(repo.removed) != 1 || repo.removed[0] != "member@example.com" {
		t.Fatalf("removed users = %v", repo.removed)
	}
}

func TestRemoveKeepsTheUserActiveWhenRevocationFails(t *testing.T) {
	repo := newMemoryRepository(service.User{Email: "member@example.com", Role: ""})
	wantErr := errors.New("revoke failed")
	users := service.New(repo, service.WithRemovalCleanup(&removalCleanup{err: wantErr}))

	if err := users.Remove(context.Background(), admin, "member@example.com"); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want cleanup failure", err)
	}
	if len(repo.removed) != 0 {
		t.Fatalf("user was deleted before cleanup succeeded: %v", repo.removed)
	}
}

// Only administrators change the directory, and a refused caller leaves no
// audit entry and no change.
func TestOnlyAdministratorsChangeTheDirectory(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(
		service.User{Email: "owner@example.com", Role: user.RoleAdmin},
		service.User{Email: "member@example.com"},
	)
	log := &auditLog{}
	users := service.New(repo, service.WithAudit(log), service.WithSignIn(signIn{googleEnabled: true}))

	if err := users.AuthorizeAdmin(member); !errors.Is(err, user.ErrAdminRequired) {
		t.Fatalf("AuthorizeAdmin(member) = %v", err)
	}
	if err := users.AuthorizeAdmin(admin); err != nil {
		t.Fatalf("AuthorizeAdmin(admin) = %v", err)
	}
	if err := users.AuthorizeInvite(member); !errors.Is(err, user.ErrAdminRequired) {
		t.Fatalf("AuthorizeInvite(member) = %v", err)
	}
	if _, err := users.Invite(ctx, member, "new@example.com", ""); !errors.Is(err, user.ErrAdminRequired) {
		t.Fatalf("Invite(member) = %v", err)
	}
	if _, err := users.SetRole(ctx, member, "member@example.com", user.RoleAdmin); !errors.Is(err, user.ErrAdminRequired) {
		t.Fatalf("SetRole(member) = %v", err)
	}
	if err := users.Remove(ctx, member, "owner@example.com"); !errors.Is(err, user.ErrAdminRequired) {
		t.Fatalf("Remove(member) = %v", err)
	}
	if count, _ := repo.Count(ctx); count != 2 || len(log.entries) != 0 {
		t.Fatalf("count = %d, audit = %v; want no change and no entry", count, log.actions())
	}
}

// Invitations need Google sign-in, because invited users sign in with it.
func TestInviteNeedsGoogleSignIn(t *testing.T) {
	ctx := context.Background()
	for name, options := range map[string][]service.Option{
		"not configured": {service.WithSignIn(signIn{})},
		"no sign-in":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			repo := newMemoryRepository()
			log := &auditLog{}
			users := service.New(repo, append(options, service.WithAudit(log))...)
			if err := users.AuthorizeInvite(admin); !errors.Is(err, user.ErrGoogleSignInRequired) {
				t.Fatalf("AuthorizeInvite = %v", err)
			}
			if _, err := users.Invite(ctx, admin, "new@example.com", ""); !errors.Is(err, user.ErrGoogleSignInRequired) {
				t.Fatalf("Invite = %v", err)
			}
			if len(repo.users) != 0 || len(log.entries) != 0 {
				t.Fatalf("users = %v, audit = %v; want neither", repo.users, log.actions())
			}
		})
	}

	repo := newMemoryRepository()
	log := &auditLog{}
	users := service.New(repo, service.WithAudit(log), service.WithSignIn(signIn{googleEnabled: true}))
	invited, err := users.Invite(ctx, coreaccess.Caller{Email: "owner@example.com", IsAdmin: true}, " New@Example.com ", "")
	if err != nil {
		t.Fatal(err)
	}
	if invited.Email != "new@example.com" || invited.AddedBy != "owner@example.com" || invited.AddedAt == 0 {
		t.Fatalf("invited = %+v", invited)
	}
	if want := []string{coreaudit.ActionUserInvite}; !reflect.DeepEqual(log.actions(), want) {
		t.Fatalf("audit = %v, want %v", log.actions(), want)
	}
}

// The local administrator keeps the admin role and stays in the directory;
// those refusals are not audited because nothing was attempted.
func TestTheLocalAdministratorIsNeitherDemotedNorRemoved(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(
		service.User{Email: "local@example.com", Role: user.RoleAdmin},
		service.User{Email: "owner@example.com", Role: user.RoleAdmin},
	)
	log := &auditLog{}
	cleanup := &removalCleanup{}
	users := service.New(repo, service.WithAudit(log), service.WithRemovalCleanup(cleanup),
		service.WithSignIn(signIn{localAdmin: "local@example.com"}))

	if _, err := users.SetRole(ctx, admin, "Local@Example.com", ""); !errors.Is(err, user.ErrCannotDemoteLocalAdmin) {
		t.Fatalf("demote = %v", err)
	}
	if err := users.Remove(ctx, admin, "local@example.com"); !errors.Is(err, user.ErrCannotRemoveLocalAdmin) {
		t.Fatalf("remove = %v", err)
	}
	if len(log.entries) != 0 || len(cleanup.emails) != 0 || len(repo.removed) != 0 {
		t.Fatalf("audit = %v, cleanup = %v, removed = %v; want none", log.actions(), cleanup.emails, repo.removed)
	}

	// Keeping the admin role is not a demotion.
	kept, err := users.SetRole(ctx, admin, "local@example.com", user.RoleAdmin)
	if err != nil || kept.Role != user.RoleAdmin {
		t.Fatalf("keep admin = %+v, %v", kept, err)
	}
	if want := []string{coreaudit.ActionUserRoleChange}; !reflect.DeepEqual(log.actions(), want) {
		t.Fatalf("audit = %v, want %v", log.actions(), want)
	}
}

// The directory never loses its last administrator, and those refusals are
// audited.
func TestTheLastAdministratorIsNeitherDemotedNorRemoved(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepository(service.User{Email: "owner@example.com", Role: user.RoleAdmin})
	log := &auditLog{}
	users := service.New(repo, service.WithAudit(log))

	if _, err := users.SetRole(ctx, admin, "owner@example.com", ""); !errors.Is(err, user.ErrCannotDemoteLastAdmin) {
		t.Fatalf("demote = %v", err)
	}
	if err := users.Remove(ctx, admin, "owner@example.com"); !errors.Is(err, user.ErrCannotRemoveLastAdmin) {
		t.Fatalf("remove = %v", err)
	}
	if want := []string{coreaudit.ActionUserRoleChange, coreaudit.ActionUserRemove}; !reflect.DeepEqual(log.actions(), want) {
		t.Fatalf("audit = %v, want %v", log.actions(), want)
	}
	for _, entry := range log.entries {
		if entry.OK || entry.Target.ID != "owner@example.com" {
			t.Fatalf("entry = %+v, want a failure for owner@example.com", entry)
		}
	}
}

// Lookups normalize the email, and a directory without a repository is empty.
func TestLookups(t *testing.T) {
	ctx := context.Background()
	users := service.New(newMemoryRepository(
		service.User{Email: "owner@example.com", Role: user.RoleAdmin},
		service.User{Email: "member@example.com"},
	))

	if found, err := users.Get(ctx, " Owner@Example.com "); err != nil || found == nil || found.Email != "owner@example.com" {
		t.Fatalf("Get = %+v, %v", found, err)
	}
	if _, err := users.Get(ctx, "not-an-email"); !errors.Is(err, user.ErrInvalidEmail) {
		t.Fatalf("Get(invalid) = %v", err)
	}
	if ok, err := users.IsAdmin(ctx, "OWNER@example.com"); !ok || err != nil {
		t.Fatalf("IsAdmin(owner) = %t, %v", ok, err)
	}
	if ok, err := users.IsAdmin(ctx, "member@example.com"); ok || err != nil {
		t.Fatalf("IsAdmin(member) = %t, %v", ok, err)
	}
	if ok, err := users.IsRegistered(ctx, " member@example.com"); !ok || err != nil {
		t.Fatalf("IsRegistered(member) = %t, %v", ok, err)
	}
	if ok, err := users.IsRegistered(ctx, ""); ok || err != nil {
		t.Fatalf("IsRegistered(blank) = %t, %v", ok, err)
	}
	if count, err := users.Count(ctx); count != 2 || err != nil {
		t.Fatalf("Count = %d, %v", count, err)
	}

	empty := service.New(nil)
	if list, err := empty.List(ctx); list != nil || err != nil {
		t.Fatalf("List without a repository = %v, %v", list, err)
	}
	if _, err := empty.Get(ctx, "owner@example.com"); !errors.Is(err, user.ErrNotFound) {
		t.Fatalf("Get without a repository = %v", err)
	}
}

func TestNormalizeRole(t *testing.T) {
	for input, want := range map[string]service.Role{
		"admin": user.RoleAdmin, " ADMIN ": user.RoleAdmin, "": "", "member": "", "Member": "", "owner": "owner",
	} {
		got := service.NormalizeRole(input)
		if got != want {
			t.Fatalf("NormalizeRole(%q) = %q, want %q", input, got, want)
		}
		if valid := got.Valid(); valid != (want != "owner") {
			t.Fatalf("Role(%q).Valid() = %t", got, valid)
		}
	}
}

// A store failure reaches the caller unchanged, and a failed change is still
// audited.
func TestStoreFailuresReachTheCaller(t *testing.T) {
	ctx := context.Background()
	storeErr := errors.New("disk on fire")
	log := &auditLog{}
	users := service.New(failingRepository{err: storeErr}, service.WithAudit(log),
		service.WithSignIn(signIn{googleEnabled: true}))

	if _, err := users.List(ctx); !errors.Is(err, storeErr) {
		t.Fatalf("List = %v", err)
	}
	if _, err := users.Get(ctx, "owner@example.com"); !errors.Is(err, storeErr) {
		t.Fatalf("Get = %v", err)
	}
	if _, err := users.IsAdmin(ctx, "owner@example.com"); !errors.Is(err, storeErr) {
		t.Fatalf("IsAdmin = %v", err)
	}
	if _, err := users.IsRegistered(ctx, "owner@example.com"); !errors.Is(err, storeErr) {
		t.Fatalf("IsRegistered = %v", err)
	}
	if _, err := users.Count(ctx); !errors.Is(err, storeErr) {
		t.Fatalf("Count = %v", err)
	}
	if _, err := users.Invite(ctx, admin, "new@example.com", ""); !errors.Is(err, storeErr) {
		t.Fatalf("Invite = %v", err)
	}
	if _, err := users.SetRole(ctx, admin, "owner@example.com", ""); !errors.Is(err, storeErr) {
		t.Fatalf("SetRole = %v", err)
	}
	if err := users.Remove(ctx, admin, "owner@example.com"); !errors.Is(err, storeErr) {
		t.Fatalf("Remove = %v", err)
	}
	if want := []string{coreaudit.ActionUserInvite, coreaudit.ActionUserRoleChange, coreaudit.ActionUserRemove}; !reflect.DeepEqual(log.actions(), want) {
		t.Fatalf("audit = %v, want %v", log.actions(), want)
	}
	for _, entry := range log.entries {
		if entry.OK || entry.Error != storeErr.Error() {
			t.Fatalf("entry = %+v, want the store failure", entry)
		}
	}
}

// A store failure while counting administrators stops a demotion or removal.
func TestAdminCountFailuresStopTheChange(t *testing.T) {
	ctx := context.Background()
	storeErr := errors.New("list failed")
	repo := &listFailingRepository{
		memoryRepository: newMemoryRepository(service.User{Email: "owner@example.com", Role: user.RoleAdmin}),
		err:              storeErr,
	}
	users := service.New(repo)
	if _, err := users.SetRole(ctx, admin, "owner@example.com", ""); !errors.Is(err, storeErr) {
		t.Fatalf("SetRole = %v", err)
	}
	if err := users.Remove(ctx, admin, "owner@example.com"); !errors.Is(err, storeErr) {
		t.Fatalf("Remove = %v", err)
	}
	if found, _ := repo.Get(ctx, "owner@example.com"); found == nil || found.Role != user.RoleAdmin {
		t.Fatalf("owner = %+v, want unchanged", found)
	}
}

// FirstAdmin is the administrator added first, whatever the email order;
// members never count, and a tie goes to the first listed.
func TestFirstAdminIsTheOldestAdministrator(t *testing.T) {
	ctx := context.Background()
	users := service.New(newMemoryRepository(
		service.User{Email: "zoe@example.com", Role: user.RoleAdmin, AddedAt: 5},
		service.User{Email: "amy@example.com", Role: user.RoleAdmin, AddedAt: 9},
		service.User{Email: "early@example.com", AddedAt: 1},
		service.User{Email: "tie-b@example.com", Role: user.RoleAdmin, AddedAt: 7},
	))
	first, err := users.FirstAdmin(ctx)
	if err != nil || first == nil || first.Email != "zoe@example.com" {
		t.Fatalf("FirstAdmin() = %+v, %v; want zoe@example.com", first, err)
	}

	tied := service.New(newMemoryRepository(
		service.User{Email: "tie-b@example.com", Role: user.RoleAdmin, AddedAt: 3},
		service.User{Email: "tie-a@example.com", Role: user.RoleAdmin, AddedAt: 3},
	))
	if first, err := tied.FirstAdmin(ctx); err != nil || first == nil || first.Email != "tie-a@example.com" {
		t.Fatalf("tied FirstAdmin() = %+v, %v; want the first listed, tie-a@example.com", first, err)
	}

	members := service.New(newMemoryRepository(service.User{Email: "member@example.com", AddedAt: 1}))
	if first, err := members.FirstAdmin(ctx); err != nil || first != nil {
		t.Fatalf("FirstAdmin() without administrators = %+v, %v; want nil", first, err)
	}

	broken := errors.New("disk on fire")
	if first, err := service.New(failingRepository{err: broken}).FirstAdmin(ctx); !errors.Is(err, broken) || first != nil {
		t.Fatalf("FirstAdmin() on a failing store = %+v, %v; want the store error", first, err)
	}
}
