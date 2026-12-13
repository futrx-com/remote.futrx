package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	"github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

type inviteCredentials struct{ failure error }

func (c inviteCredentials) IssueTemporaryPassword(context.Context, string) (string, error) {
	return "test password", c.failure
}
func (c inviteCredentials) DeleteAccountCredential(context.Context, string) error { return nil }
func (c inviteCredentials) PasswordStateFor(string) (bool, bool)                  { return true, true }

func TestInvitationRollsBackOnCredentialFailure(t *testing.T) {
	ctx := t.Context()
	directory := service.New(newMemoryRepository(), service.WithInvitations(inviteCredentials{errors.New("write failed")}, nil))
	req := service.InviteRequest{Email: "invited@example.com", Method: user.MethodPassword}
	if _, err := directory.InviteAccount(ctx, admin, req); !errors.Is(err, user.ErrAccountNotCreated) {
		t.Fatalf("expected rollback, got %v", err)
	}
	if account, err := directory.Get(ctx, req.Email); err != nil || account != nil {
		t.Fatalf("unexpected account after rollback: %v, %v", account, err)
	}
}

func TestInvitationDeliveryFailurePreservesCredentials(t *testing.T) {
	ctx := t.Context()
	const email = "invited@example.com"
	calls := 0
	deliver := func(_ context.Context, address, password string, reset bool) (service.Delivery, string) {
		if address != email || password != "test password" || reset != (calls == 1) {
			t.Fatal("unexpected delivery arguments")
		}
		calls++
		return user.DeliveryFailed, "delivery failed"
	}
	directory := service.New(newMemoryRepository(), service.WithInvitations(inviteCredentials{}, deliver))
	result, err := directory.InviteAccount(ctx, admin, service.InviteRequest{Email: email, Method: user.MethodPassword, SendEmail: true})
	if err != nil || result.Delivery != user.DeliveryFailed || result.TemporaryPassword == "" {
		t.Fatalf("failed delivery lost invitation: %v", err)
	}
	result, err = directory.ResetTemporaryPassword(ctx, admin, service.ResetRequest{Email: email, SendEmail: true})
	if err != nil || result.Delivery != user.DeliveryFailed || result.TemporaryPassword == "" || calls != 2 {
		t.Fatalf("failed delivery lost reset: %v", err)
	}
}
