package tests

import (
	"errors"
	"regexp"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
)

func TestInvitedPasswordLifecycle(t *testing.T) {
	ctx := t.Context()
	const email = "invited@example.com"
	users := newAuthTestUsers()
	users.roles[email] = false
	dir := t.TempDir()
	store := &authTestStore{}
	open := func() *service.Service {
		credentials, err := storage.NewCredentialStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		opts := authTestOptions()
		opts.AccountCredentials = credentials
		return newAuthTestServiceWithOptions(t, store, users, service.User{}, opts)
	}
	svc := open()
	password, err := svc.IssueTemporaryPassword(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile("^[" + auth.TemporaryPasswordAlphabet + "]{5}(-[" + auth.TemporaryPasswordAlphabet + "]{5}){3}$").MatchString(password) {
		t.Fatal("invalid temporary password format")
	}
	svc = open()
	pending, err := svc.CompletePasswordLogin(ctx, email, password, "", "")
	if err != nil || !pending.PasswordChangeRequired || pending.CookieValue != "" {
		t.Fatalf("expected pending login after restart, got %v", err)
	}
	const replacement = "new invited password"
	type outcome struct {
		result service.LoginResult
		err    error
	}
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			result, err := svc.CompleteInitialPasswordChange(ctx, pending.PasswordChangeToken, replacement, "", "")
			results <- outcome{result, err}
		}()
	}
	var session string
	for range 2 {
		attempt := <-results
		if errors.Is(attempt.err, auth.ErrInvalidPasswordChange) {
			continue
		}
		if attempt.err != nil || !attempt.result.Completed || session != "" {
			t.Fatalf("expected exactly one successful change, got %v", attempt.err)
		}
		session = attempt.result.CookieValue
	}
	if _, err = svc.CurrentSession(ctx, session); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.IssueTemporaryPassword(ctx, email); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.CurrentSession(ctx, session); err == nil {
		t.Fatal("session survived reset")
	}
	svc = open()
	if _, err = svc.CompletePasswordLogin(ctx, email, replacement, "", ""); err == nil {
		t.Fatal("previous password survived reset and restart")
	}
	if err = svc.DeleteAccountCredential(ctx, email); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.IssueTemporaryPassword(ctx, email); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.CompleteInitialPasswordChange(ctx, pending.PasswordChangeToken, replacement, "", ""); !errors.Is(err, auth.ErrInvalidPasswordChange) {
		t.Fatalf("old token reused after reinvite: %v", err)
	}
}
