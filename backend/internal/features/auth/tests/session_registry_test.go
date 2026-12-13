package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

func newTestSessionRegistry() *service.SessionRegistry {
	return service.NewSessionRegistry(newAuthTestSessionRegistryStore(), authTestOptions().SessionHistoryLimit)
}

func TestSingleSessionEnabledSupersedesEarlierSession(t *testing.T) {
	r := newTestSessionRegistry()
	email := "user@example.com"
	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{SingleSessionEnabled: true}); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}

	sidA, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "1.1.1.1", "ua-a")
	if err != nil {
		t.Fatalf("IssueForAccount (1st): %v", err)
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: sidA}) != nil {
		t.Fatal("first session should be active immediately after issuance")
	}

	sidB, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "2.2.2.2", "ua-b")
	if err != nil {
		t.Fatalf("IssueForAccount (2nd): %v", err)
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: sidA}) == nil {
		t.Fatal("first session should be superseded by the second")
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: sidB}) != nil {
		t.Fatal("second session should be active")
	}
}

func TestSingleSessionDisabledKeepsBothSessionsActive(t *testing.T) {
	r := newTestSessionRegistry()
	email := "user@example.com"
	// SingleSessionEnabled left off (default).
	sidA, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatalf("IssueForAccount (1st): %v", err)
	}
	sidB, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatalf("IssueForAccount (2nd): %v", err)
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: sidA}) != nil || r.IsActive(context.Background(), service.Session{Email: email, SID: sidB}) != nil {
		t.Fatal("both sessions should remain active when single-session is off")
	}
}

func TestRevokeInvalidatesActiveAndLegacyEmptySessions(t *testing.T) {
	r := newTestSessionRegistry()
	email := "user@example.com"
	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{SingleSessionEnabled: true}); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}
	sid, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	if err := r.Revoke(context.Background(), email); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: sid}) == nil {
		t.Fatal("session should be inactive after Revoke")
	}
	if r.IsActive(context.Background(), service.Session{Email: email, SID: ""}) == nil {
		t.Fatal("legacy empty-SID session should remain inactive after Revoke")
	}
}

func TestHistoryOnlyRecordedWhenEnabled(t *testing.T) {
	r := newTestSessionRegistry()
	email := "user@example.com"

	if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "", ""); err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	history, err := r.History(context.Background(), email)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history.Entries) != 0 {
		t.Fatalf("history recorded with HistoryEnabled off: %+v", history)
	}

	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{HistoryEnabled: true}); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}
	if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, "1.2.3.4", "ua"); err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	history, err = r.History(context.Background(), email)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history.Entries) != 1 || history.Entries[0].IP != "1.2.3.4" {
		t.Fatalf("history = %+v, want one entry with recorded IP", history)
	}
}

func TestHistoryUsesConfiguredLimit(t *testing.T) {
	r := service.NewSessionRegistry(newAuthTestSessionRegistryStore(), 2)
	email := "user@example.com"
	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{HistoryEnabled: true}); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}
	for _, ip := range []string{"1.1.1.1", "2.2.2.2", "3.3.3.3"} {
		if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPassword, ip, ""); err != nil {
			t.Fatalf("IssueForAccount(%s): %v", ip, err)
		}
	}
	history, err := r.History(context.Background(), email)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history.Entries) != 2 {
		t.Fatalf("history length = %d, want configured limit 2", len(history.Entries))
	}
	if history.Entries[0].IP != "3.3.3.3" || history.Entries[1].IP != "2.2.2.2" {
		t.Fatalf("history = %+v, want two newest entries", history.Entries)
	}
}

func TestAlertOnlySetWhenEnabledAndRecoveryCodeUsed(t *testing.T) {
	r := newTestSessionRegistry()
	email := "user@example.com"

	// Recovery-code login with the alert flag off: no alert.
	if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPasswordRecoveryCode, "", ""); err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	if alert, _ := r.PendingAlert(context.Background(), email); alert != nil {
		t.Fatalf("alert set with RecoveryCodeAlertEnabled off: %+v", alert)
	}

	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{RecoveryCodeAlertEnabled: true}); err != nil {
		t.Fatalf("SetPreferences: %v", err)
	}

	// Normal TOTP login with the flag on: still no alert.
	if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodPasswordTOTP, "", ""); err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	if alert, _ := r.PendingAlert(context.Background(), email); alert != nil {
		t.Fatalf("alert set for a non-recovery-code login: %+v", alert)
	}

	// Recovery-code login with the flag on: alert set.
	if _, err := r.IssueForAccount(context.Background(), email, auth.SignInMethodGoogleRecoveryCode, "9.9.9.9", "ua"); err != nil {
		t.Fatalf("IssueForAccount: %v", err)
	}
	alert, err := r.PendingAlert(context.Background(), email)
	if err != nil {
		t.Fatalf("PendingAlert: %v", err)
	}
	if alert == nil || alert.Method != auth.SignInMethodGoogleRecoveryCode {
		t.Fatalf("alert = %+v, want a recovery-code alert", alert)
	}

	if err := r.AckAlert(context.Background(), email); err != nil {
		t.Fatalf("AckAlert: %v", err)
	}
	if alert, _ := r.PendingAlert(context.Background(), email); alert != nil {
		t.Fatalf("alert still present after AckAlert: %+v", alert)
	}
}

type failingSessionRegistryReadStore struct {
	*authTestSessionRegistryStore
}

func (failingSessionRegistryReadStore) Get(context.Context, string) (*auth.SessionRegistryRecord, error) {
	return nil, errors.New("registry unavailable")
}

func TestIsActiveExistingBehavior(t *testing.T) {
	const email = "user@example.com"
	for _, tc := range []struct {
		name   string
		record *auth.SessionRegistryRecord
		failed bool
		want   bool
	}{
		{name: "missing record", want: true},
		{name: "single-session off", record: &auth.SessionRegistryRecord{ActiveSessionID: "another-session"}, want: true},
		{name: "superseded session", record: &auth.SessionRegistryRecord{Preferences: auth.SecurityPreferences{SingleSessionEnabled: true}, ActiveSessionID: "another-session"}},
		{name: "store read error fails open", failed: true, want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			memory := newAuthTestSessionRegistryStore()
			if tc.record != nil {
				memory.records[email] = *tc.record
			}
			var store service.SessionRegistryStore = memory
			if tc.failed {
				store = failingSessionRegistryReadStore{memory}
			}
			registry := service.NewSessionRegistry(store, authTestOptions().SessionHistoryLimit)
			if got := (registry.IsActive(context.Background(), service.Session{Email: email, SID: "session-under-test"}) == nil); got != tc.want {
				t.Fatalf("IsActive = %v, want %v", got, tc.want)
			}
		})
	}
}
