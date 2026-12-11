package service

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
	userstorage "github.com/futrx-com/remote.futrx.com/internal/features/user/storage"
	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileauth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filesessions"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filetwofactor"
)

// userCompositionAudit records the actions the user directory audits.
type userCompositionAudit struct {
	mu      sync.Mutex
	actions []string
}

// Record keeps the entry's action.
func (a *userCompositionAudit) Record(_ context.Context, entry coreaudit.Entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.actions = append(a.actions, entry.Action)
}

// userCompositionCleanup records whose resources were revoked.
type userCompositionCleanup struct {
	emails []string
}

// CleanupRemovedUser records email.
func (c *userCompositionCleanup) CleanupRemovedUser(_ context.Context, email string) error {
	c.emails = append(c.emails, email)
	return nil
}

// The wiring gives the user directory the real auth service, the audit log,
// and the removal cleanup. Without the auth service the local administrator
// could be demoted or removed, so this pins each collaborator newUsers wires.
func TestNewUsersWiresAuthAuditAndRemovalCleanup(t *testing.T) {
	ctx := context.Background()
	authStore := fileauth.New(t.TempDir())
	if err := authStore.CreateLocalAdmin(ctx, serviceauth.LocalAdminCredential{
		Email: "local@example.com", PasswordHash: "unused",
	}); err != nil {
		t.Fatal(err)
	}
	twoFactor, err := filetwofactor.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := filesessions.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	auth, err := NewAuth(ctx, authStore, nil, "https://remote.example.com", twoFactor, sessions, AuthOptions{
		PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 10,
		SessionHistoryLimit: 20, SetupTokenTTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := userstorage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, seeded := range []userservice.User{
		{Email: "local@example.com", Role: user.RoleAdmin},
		{Email: "owner@example.com", Role: user.RoleAdmin},
		{Email: "member@example.com"},
	} {
		if err := store.Add(ctx, seeded); err != nil {
			t.Fatal(err)
		}
	}
	audit := &userCompositionAudit{}
	cleanup := &userCompositionCleanup{}
	users := newUsers(store, auth, audit, cleanup)
	admin := coreaccess.Caller{Email: "owner@example.com", IsAdmin: true}

	if _, err := users.SetRole(ctx, admin, "local@example.com", ""); !errors.Is(err, user.ErrCannotDemoteLocalAdmin) {
		t.Fatalf("demote the local administrator = %v", err)
	}
	if err := users.Remove(ctx, admin, "local@example.com"); !errors.Is(err, user.ErrCannotRemoveLocalAdmin) {
		t.Fatalf("remove the local administrator = %v", err)
	}
	if err := users.AuthorizeInvite(admin); !errors.Is(err, user.ErrGoogleSignInRequired) {
		t.Fatalf("invite before Google sign-in = %v", err)
	}
	if err := auth.ConfigureGoogleOAuth(ctx, serviceauth.OAuthConfig{GoogleClientID: "id", GoogleClientSecret: "secret"}); err != nil {
		t.Fatal(err)
	}
	if _, err := users.Invite(ctx, admin, "new@example.com", ""); err != nil {
		t.Fatalf("invite after Google sign-in = %v", err)
	}
	if err := users.Remove(ctx, admin, "member@example.com"); err != nil {
		t.Fatalf("remove a member = %v", err)
	}

	if want := []string{"member@example.com"}; !reflect.DeepEqual(cleanup.emails, want) {
		t.Fatalf("revoked = %v, want %v", cleanup.emails, want)
	}
	if want := []string{coreaudit.ActionUserInvite, coreaudit.ActionUserRemove}; !reflect.DeepEqual(audit.actions, want) {
		t.Fatalf("audited = %v, want %v", audit.actions, want)
	}
}
