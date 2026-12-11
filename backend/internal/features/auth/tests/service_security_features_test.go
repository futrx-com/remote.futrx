package tests

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"testing"
	"time"
)

const testAdminPassword = "correct horse battery staple"

func newTestServiceWithLocalAdmin(t *testing.T) (*service.Service, string) {
	t.Helper()
	svc, email, _ := newTestServiceWithLocalAdminAndTwoFactorStore(t)
	return svc, email
}

// newTestServiceWithLocalAdminAndTwoFactorStore is newTestServiceWithLocalAdmin
// that also returns the two-factor store the Service was built with.
func newTestServiceWithLocalAdminAndTwoFactorStore(t *testing.T) (*service.Service, string, *authTestTwoFactorStore) {
	t.Helper()
	store := &authTestStore{}
	users := newAuthTestUsers()
	svc, twoFactorStore := newAuthTestServiceWithTwoFactorStore(t, store, users, service.User{}, authTestOptions())
	email := "admin@example.com"
	token := issueSetupTokenForTest(t, svc, store)
	if _, err := svc.ClaimLocalAdmin(context.Background(), service.ClaimRequest{Email: email, Password: testAdminPassword, SetupToken: token}); err != nil {
		t.Fatalf("ClaimLocalAdmin: %v", err)
	}
	return svc, email, twoFactorStore
}

// TestAllSecurityFlagsOffLeavesLoginUnchanged is the "2FA off, single-session
// off, history off, alert off" baseline every other case in this file is
// compared against.
func TestAllSecurityFlagsOffLeavesLoginUnchanged(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)

	result, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "1.2.3.4", "ua-1")
	if err != nil {
		t.Fatalf("CompletePasswordLogin: %v", err)
	}
	if !result.Completed || result.CookieValue == "" {
		t.Fatalf("expected an immediately completed login, got %+v", result)
	}
	session, err := svc.CurrentSession(context.Background(), result.CookieValue)
	if err != nil {
		t.Fatalf("CurrentSession: %v", err)
	}
	if session.SID != "" {
		t.Fatalf("SID = %q, want empty when no SecurityPreferences flag is on", session.SID)
	}

	// Logging in again from a different "device" does not invalidate the
	// first cookie, matching today's unconditional multi-device behavior.
	second, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "5.6.7.8", "ua-2")
	if err != nil {
		t.Fatalf("CompletePasswordLogin (2nd): %v", err)
	}
	if _, err := svc.CurrentSession(context.Background(), result.CookieValue); err != nil {
		t.Fatalf("first cookie should still be valid: %v", err)
	}
	if _, err := svc.CurrentSession(context.Background(), second.CookieValue); err != nil {
		t.Fatalf("second cookie should be valid: %v", err)
	}
}

// TestTwoFactorEnabledRequiresChallengeIndependentlyOfOtherFlags exercises
// the 2FA-only branch: password login returns a pending result, and the
// verify-equivalent call (CompleteTwoFactorChallenge) completes it.
func TestTwoFactorEnabledRequiresChallengeIndependentlyOfOtherFlags(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	enrollToken, _, _, err := svc.BeginTwoFactorEnrollment(context.Background(), email)
	if err != nil {
		t.Fatalf("BeginTwoFactorEnrollment: %v", err)
	}
	pending, err := service.NewPendingEnrollmentPayload([]byte(authTestSessionKey)).Verify(enrollToken)
	if err != nil {
		t.Fatalf("decode enrollment token: %v", err)
	}
	code := service.TOTPCode(pending.Secret, time.Now())
	if _, _, err := svc.ConfirmTwoFactorEnrollment(context.Background(), email, enrollToken, code); err != nil {
		t.Fatalf("ConfirmTwoFactorEnrollment: %v", err)
	}

	result, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "", "")
	if err != nil {
		t.Fatalf("CompletePasswordLogin: %v", err)
	}
	if result.Completed || result.PendingToken == "" {
		t.Fatalf("expected a pending 2FA challenge, got %+v", result)
	}

	nextCode := service.TOTPCode(pending.Secret, time.Now())
	completed, err := svc.CompleteTwoFactorChallenge(context.Background(), result.PendingToken, nextCode, "", "")
	if err != nil {
		t.Fatalf("CompleteTwoFactorChallenge: %v", err)
	}
	if !completed.Completed || completed.CookieValue == "" {
		t.Fatalf("expected the challenge to complete the login, got %+v", completed)
	}
	if _, err := svc.CurrentSession(context.Background(), completed.CookieValue); err != nil {
		t.Fatalf("CurrentSession after 2FA challenge: %v", err)
	}
}

// TestSingleSessionSupersedesWithoutTwoFactor confirms single active session
// is independent of 2FA: a plain password login, with no 2FA challenge
// involved, still supersedes an earlier device once the flag is on.
func TestSingleSessionSupersedesWithoutTwoFactor(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	if err := svc.SetSecurityPreferences(context.Background(), email, service.SecurityPreferences{SingleSessionEnabled: true}); err != nil {
		t.Fatalf("SetSecurityPreferences: %v", err)
	}

	first, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "1.1.1.1", "ua-1")
	if err != nil {
		t.Fatalf("CompletePasswordLogin (1st): %v", err)
	}
	if !first.Completed {
		t.Fatalf("expected immediate completion with 2FA off, got %+v", first)
	}
	if _, err := svc.CurrentSession(context.Background(), first.CookieValue); err != nil {
		t.Fatalf("first session should be valid immediately: %v", err)
	}

	second, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "2.2.2.2", "ua-2")
	if err != nil {
		t.Fatalf("CompletePasswordLogin (2nd): %v", err)
	}
	if _, err := svc.CurrentSession(context.Background(), first.CookieValue); !errors.Is(err, auth.ErrSessionSuperseded) {
		t.Fatalf("first session error = %v, want %v", err, auth.ErrSessionSuperseded)
	}
	if _, err := svc.CurrentSession(context.Background(), second.CookieValue); err != nil {
		t.Fatalf("second session should be valid: %v", err)
	}
}

// TestHistoryEnabledAloneRecordsSignIns confirms history works without
// single-session enforcement.
func TestHistoryEnabledAloneRecordsSignIns(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	if err := svc.SetSecurityPreferences(context.Background(), email, service.SecurityPreferences{HistoryEnabled: true}); err != nil {
		t.Fatalf("SetSecurityPreferences: %v", err)
	}

	if _, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "9.9.9.9", "test-agent"); err != nil {
		t.Fatalf("CompletePasswordLogin: %v", err)
	}
	// SecuritySummary.Sessions is the session registry's History entries.
	summary, err := svc.SecuritySummary(context.Background(), email)
	if err != nil {
		t.Fatalf("SecuritySummary: %v", err)
	}
	history := summary.Sessions
	if len(history) != 1 || history[0].IP != "9.9.9.9" || history[0].Method != auth.SignInMethodPassword {
		t.Fatalf("history = %+v, want one password sign-in from 9.9.9.9", history)
	}

	// Logging in again does not force single-session supersession, since
	// that flag is independently off.
	if _, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "8.8.8.8", "ua"); err != nil {
		t.Fatalf("CompletePasswordLogin (2nd): %v", err)
	}
	summary, _ = svc.SecuritySummary(context.Background(), email)
	if len(summary.Sessions) != 2 {
		t.Fatalf("history = %+v, want two entries", summary.Sessions)
	}
}

// TestRecoveryCodeAlertRequiresTwoFactorAndFiresOnRecoveryCodeUse checks that
// the alert is populated on Status only when RecoveryCodeAlertEnabled is on
// and a login actually used a recovery code, and clears on AckAlert.
func TestRecoveryCodeAlertRequiresTwoFactorAndFiresOnRecoveryCodeUse(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	enrollToken, _, _, err := svc.BeginTwoFactorEnrollment(context.Background(), email)
	if err != nil {
		t.Fatalf("BeginTwoFactorEnrollment: %v", err)
	}
	pending, err := service.NewPendingEnrollmentPayload([]byte(authTestSessionKey)).Verify(enrollToken)
	if err != nil {
		t.Fatalf("decode enrollment token: %v", err)
	}
	code := service.TOTPCode(pending.Secret, time.Now())
	recoveryCodes, _, err := svc.ConfirmTwoFactorEnrollment(context.Background(), email, enrollToken, code)
	if err != nil {
		t.Fatalf("ConfirmTwoFactorEnrollment: %v", err)
	}
	if err := svc.SetSecurityPreferences(context.Background(), email, service.SecurityPreferences{RecoveryCodeAlertEnabled: true}); err != nil {
		t.Fatalf("SetSecurityPreferences: %v", err)
	}

	result, err := svc.CompletePasswordLogin(context.Background(), email, testAdminPassword, "", "")
	if err != nil {
		t.Fatalf("CompletePasswordLogin: %v", err)
	}
	if result.Completed {
		t.Fatal("expected a pending 2FA challenge")
	}
	completed, err := svc.CompleteTwoFactorChallenge(context.Background(), result.PendingToken, recoveryCodes[0], "", "")
	if err != nil {
		t.Fatalf("CompleteTwoFactorChallenge with recovery code: %v", err)
	}
	if !completed.Completed {
		t.Fatalf("expected the recovery-code challenge to complete the login: %+v", completed)
	}

	status := svc.Status(context.Background(), completed.CookieValue)
	if status.SecurityAlert == nil {
		t.Fatal("Status did not surface the recovery-code alert")
	}
	if status.SecurityAlert.Method != auth.SignInMethodPasswordRecoveryCode {
		t.Fatalf("alert method = %q, want %q", status.SecurityAlert.Method, auth.SignInMethodPasswordRecoveryCode)
	}

	if err := svc.AckSecurityAlert(context.Background(), email); err != nil {
		t.Fatalf("AckSecurityAlert: %v", err)
	}
	status = svc.Status(context.Background(), completed.CookieValue)
	if status.SecurityAlert != nil {
		t.Fatalf("alert still present after AckAlert: %+v", status.SecurityAlert)
	}
}
