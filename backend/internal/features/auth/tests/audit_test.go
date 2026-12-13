package tests

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
)

type loginAuditRecorder struct{ entries []audit.Entry }

func (r *loginAuditRecorder) Record(_ context.Context, entry audit.Entry) {
	r.entries = append(r.entries, entry)
}

func TestAuditLoginWaitsForSecondFactor(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	secret, _ := enrollServiceAccount(t, svc, email)
	recorder := &loginAuditRecorder{}
	service.WithAudit(recorder)(svc)
	ctx := context.Background()

	login, err := svc.CompletePasswordLogin(ctx, email, testAdminPassword, "203.0.113.1", "test")
	if err != nil || login.Completed || login.PendingToken == "" {
		t.Fatalf("expected pending second factor: %+v, %v", login, err)
	}
	if len(recorder.entries) != 0 {
		t.Fatalf("incomplete login recorded as successful: %+v", recorder.entries)
	}
	if _, err := svc.CompleteTwoFactorChallenge(ctx, login.PendingToken, "invalid", "203.0.113.1", "test"); err == nil {
		t.Fatal("invalid second factor accepted")
	}
	if len(recorder.entries) != 1 || recorder.entries[0].Action != audit.ActionAuthLoginFailure || recorder.entries[0].Actor.Email != email {
		t.Fatalf("missing failed second-factor audit: %+v", recorder.entries)
	}
	completed, err := svc.CompleteTwoFactorChallenge(ctx, login.PendingToken, service.TOTPCode(secret, time.Now()), "203.0.113.1", "test")
	if err != nil || !completed.Completed {
		t.Fatalf("complete login: %+v, %v", completed, err)
	}
	if len(recorder.entries) != 2 {
		t.Fatalf("audit count = %d, want failed attempt and completed login", len(recorder.entries))
	}
	entry := recorder.entries[1]
	if entry.Action != audit.ActionAuthLoginSuccess || !entry.OK || entry.Actor.Email != email || entry.Meta["method"] != string(auth.SignInMethodPasswordTOTP) {
		t.Fatalf("completed login audit: %+v", entry)
	}
}

func TestAuditPasswordLoginRecordsOneResult(t *testing.T) {
	svc, email := newTestServiceWithLocalAdmin(t)
	recorder := &loginAuditRecorder{}
	service.WithAudit(recorder)(svc)
	ctx := context.Background()
	if _, err := svc.CompletePasswordLogin(ctx, email, "wrong", "", ""); err == nil {
		t.Fatal("invalid password accepted")
	}
	if _, err := svc.CompletePasswordLogin(ctx, email, testAdminPassword, "", ""); err != nil {
		t.Fatal(err)
	}
	if len(recorder.entries) != 2 || recorder.entries[0].Action != audit.ActionAuthLoginFailure || recorder.entries[1].Action != audit.ActionAuthLoginSuccess {
		t.Fatalf("expected one audit entry per login: %+v", recorder.entries)
	}
}
