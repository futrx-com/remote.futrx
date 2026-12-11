package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
	userservice "github.com/futrx-com/remote.futrx.com/internal/features/user/service"
)

// UserDirectory resolves a user key to the address mail for that user goes
// to, through the user service.
//
// Users are already keyed by email in this codebase, so resolving a key to an
// address is mostly a "may we mail this person" gate: the lookup fails for
// anyone who is not registered, which is where a per-user email opt-out would
// naturally go.
type UserDirectory struct {
	users UserLookup
}

// UserLookup is the part of the user service UserDirectory reads.
type UserLookup interface {
	Get(ctx context.Context, email string) (*userservice.User, error)
}

var _ Directory = UserDirectory{}

// NewUserDirectory returns a UserDirectory that looks recipients up in users.
func NewUserDirectory(users UserLookup) UserDirectory {
	return UserDirectory{users: users}
}

// Address resolves userKey via the user directory. Only "this key names
// nobody we may mail" becomes ErrUnknownRecipient - a real lookup failure
// (a store error, a cancelled context) is returned as-is, so a caller can
// tell "the recipient does not exist" from "we could not check", which
// callers of Required mail (2FA, invitations) need to handle differently: an
// unknown recipient is a caller bug, an infrastructure failure is not.
func (d UserDirectory) Address(ctx context.Context, userKey string) (string, error) {
	if d.users == nil {
		return "", fmt.Errorf("%w: %q: no user directory", email.ErrUnknownRecipient, userKey)
	}
	found, err := d.users.Get(ctx, userKey)
	switch {
	case errors.Is(err, user.ErrNotFound), errors.Is(err, user.ErrInvalidEmail):
		return "", fmt.Errorf("%w: %q", email.ErrUnknownRecipient, userKey)
	case err != nil:
		return "", fmt.Errorf("resolve mail recipient %q: %w", userKey, err)
	case found == nil || found.Email == "":
		return "", fmt.Errorf("%w: %q", email.ErrUnknownRecipient, userKey)
	}
	return found.Email, nil
}
