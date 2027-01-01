package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/email"
	"github.com/futrx-com/remote.futrx.com/internal/modules/email/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/modules/user/service"
)

type directoryTestRepo struct {
	users   map[string]user.User
	failErr error // returned by Get for any email, instead of the normal lookup
}

func (r *directoryTestRepo) List(context.Context) ([]user.User, error) { return nil, nil }

func (r *directoryTestRepo) Get(_ context.Context, email string) (*user.User, error) {
	if r.failErr != nil {
		return nil, r.failErr
	}
	u, ok := r.users[email]
	if !ok {
		return nil, user.ErrNotFound
	}
	return &u, nil
}

func (r *directoryTestRepo) Add(context.Context, user.User) error          { return nil }
func (r *directoryTestRepo) Remove(context.Context, string) error          { return nil }
func (r *directoryTestRepo) SetName(context.Context, string, string) error { return nil }

func (r *directoryTestRepo) SetRole(context.Context, string, user.Role) error {
	return nil
}
func (r *directoryTestRepo) Count(context.Context) (int, error) { return 0, nil }

func TestUserDirectoryUnknownUser(t *testing.T) {
	repo := &directoryTestRepo{users: map[string]user.User{}}
	dir := service.NewUserDirectory(userservice.New(repo))

	_, err := dir.Address(context.Background(), "nobody@example.com")
	if !errors.Is(err, email.ErrUnknownRecipient) {
		t.Fatalf("err = %v, want ErrUnknownRecipient for a user that does not exist", err)
	}
}

func TestUserDirectoryResolvesARegisteredUser(t *testing.T) {
	repo := &directoryTestRepo{users: map[string]user.User{
		"owner@example.com": {Email: "owner@example.com"},
	}}
	dir := service.NewUserDirectory(userservice.New(repo))

	addr, err := dir.Address(context.Background(), "owner@example.com")
	if err != nil {
		t.Fatalf("Address returned %v", err)
	}
	if addr != "owner@example.com" {
		t.Errorf("addr = %q", addr)
	}
}

// TestEmailDirectoryDoesNotMaskInfrastructureErrors is the fix for a review
// finding: a store/repo failure (context deadline, disk error, ...) must not
// be reported as ErrUnknownRecipient, which a caller could mistake for "this
// user does not exist" and, for Required mail such as 2FA, wrongly treat as
// a permanent, non-retryable failure.
func TestUserDirectoryDoesNotMaskInfrastructureErrors(t *testing.T) {
	infraErr := errors.New("user store unavailable")
	repo := &directoryTestRepo{failErr: infraErr}
	dir := service.NewUserDirectory(userservice.New(repo))

	_, err := dir.Address(context.Background(), "owner@example.com")
	if !errors.Is(err, infraErr) {
		t.Fatalf("err = %v, want the underlying infrastructure error", err)
	}
	if errors.Is(err, email.ErrUnknownRecipient) {
		t.Error("an infrastructure failure must not be reported as ErrUnknownRecipient")
	}
}

func TestUserDirectoryNilUsers(t *testing.T) {
	dir := service.UserDirectory{}
	_, err := dir.Address(context.Background(), "owner@example.com")
	if !errors.Is(err, email.ErrUnknownRecipient) {
		t.Fatalf("err = %v, want ErrUnknownRecipient when there is no user directory", err)
	}
}

func TestUserDirectoryRejectsAMalformedKey(t *testing.T) {
	repo := &directoryTestRepo{users: map[string]user.User{}}
	dir := service.NewUserDirectory(userservice.New(repo))

	_, err := dir.Address(context.Background(), "not-an-email")
	if !errors.Is(err, email.ErrUnknownRecipient) {
		t.Fatalf("err = %v, want ErrUnknownRecipient for a key that is not an email", err)
	}
}

func TestUserDirectoryRejectsAUserWithoutAnAddress(t *testing.T) {
	repo := &directoryTestRepo{users: map[string]user.User{
		"owner@example.com": {},
	}}
	dir := service.NewUserDirectory(userservice.New(repo))

	_, err := dir.Address(context.Background(), "owner@example.com")
	if !errors.Is(err, email.ErrUnknownRecipient) {
		t.Fatalf("err = %v, want ErrUnknownRecipient for a user with no address", err)
	}
}
