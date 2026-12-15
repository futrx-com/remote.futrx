package tests

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

// cleanupSecurityStateStub stands in for either per-account security store
// (two-factor enrollment or session registry): both are keyed by email and
// deleted wholesale, so one stub covers both roles.
type cleanupSecurityStateStub struct {
	emails map[string]bool
	err    error
}

func (s *cleanupSecurityStateStub) Delete(_ context.Context, email string) error {
	if s.err != nil {
		return s.err
	}
	delete(s.emails, email)
	return nil
}

func TestUserRemovalCleanupPurgesTwoFactorAndSessionRegistry(t *testing.T) {
	twoFactor := &cleanupSecurityStateStub{emails: map[string]bool{
		"member@example.com": true,
		"other@example.com":  true,
	}}
	sessionRegistry := &cleanupSecurityStateStub{emails: map[string]bool{
		"member@example.com": true,
		"other@example.com":  true,
	}}
	cleanup := service.AccountCleanup{DeleteTwoFactor: twoFactor.Delete, DeleteSession: sessionRegistry.Delete}

	if err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com"); err != nil {
		t.Fatal(err)
	}
	if twoFactor.emails["member@example.com"] {
		t.Fatal("TOTP secret and recovery codes survived user removal")
	}
	if sessionRegistry.emails["member@example.com"] {
		t.Fatal("session registry entry, sign-in history and alert survived user removal")
	}
	if !twoFactor.emails["other@example.com"] || !sessionRegistry.emails["other@example.com"] {
		t.Fatal("cleanup removed security state belonging to another account")
	}
}

// A failing security store must not stop the remaining cleanup, and its error
// must still surface — the same all-or-report contract the other collaborators
// follow so a retry can finish the job.
func TestUserRemovalCleanupReportsSecurityStateFailuresWithoutSkippingTheRest(t *testing.T) {
	twoFactor := &cleanupSecurityStateStub{err: errors.New("disk full")}
	sessionRegistry := &cleanupSecurityStateStub{emails: map[string]bool{"member@example.com": true}}
	cleanup := service.AccountCleanup{DeleteTwoFactor: twoFactor.Delete, DeleteSession: sessionRegistry.Delete}

	err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com")
	if err == nil || !strings.Contains(err.Error(), "remove two-factor enrollment") {
		t.Fatalf("expected the two-factor failure to surface, got %v", err)
	}
	if sessionRegistry.emails["member@example.com"] {
		t.Fatal("session registry cleanup was skipped after the two-factor store failed")
	}
}

// Accounts that never enrolled leave both stores unwired in some compositions;
// cleanup must stay a no-op rather than panicking.
func TestUserRemovalCleanupToleratesUnwiredSecurityStores(t *testing.T) {
	if err := (service.AccountCleanup{}).CleanupRemovedUser(context.Background(), "member@example.com"); err != nil {
		t.Fatal(err)
	}
}

type failingPermissionCleanup struct{ err error }

func (f failingPermissionCleanup) RemoveUserPolicy(context.Context, string) error { return f.err }

func TestUserRemovalCleanupReportsPermissionFailuresWithoutSkippingTheRest(t *testing.T) {
	sessionRegistry := &cleanupSecurityStateStub{emails: map[string]bool{"member@example.com": true}}
	cleanup := service.AccountCleanup{
		Permissions:   failingPermissionCleanup{err: errors.New("audit disk full")},
		DeleteSession: sessionRegistry.Delete,
	}

	err := cleanup.CleanupRemovedUser(context.Background(), "member@example.com")
	if err == nil {
		t.Fatal("expected the permission cleanup failure to surface so the removal can be retried")
	}
	if sessionRegistry.emails["member@example.com"] {
		t.Fatal("remaining cleanup was skipped after the permission cleanup failed")
	}
}
