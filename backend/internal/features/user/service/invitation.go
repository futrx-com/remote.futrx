package service

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/features/user"
)

// Method is how an invited account signs in.
type Method string

// Delivery is what happened to the credentials email.
type Delivery string

// InviteRequest asks for a new account. A zero Method means Google.
type InviteRequest struct {
	Email     string
	Role      user.Role
	Method    Method
	SendEmail bool
	// InvitedBy is the administrator's email, recorded as the user's AddedBy.
	InvitedBy string
}

// ResetRequest asks for a new temporary password for an existing user.
type ResetRequest struct {
	Email     string
	SendEmail bool
}

// Result is the outcome of an invite or a reset. TemporaryPassword is set only
// for the password method and must reach the caller's response and nowhere
// else. DeliveryError is a fixed safe description, set only when Delivery is
// DeliveryFailed.
type Result struct {
	User              user.User
	Method            Method
	Delivery          Delivery
	DeliveryError     string
	TemporaryPassword string
}

// Credentials manages password credentials independently from directory entries.
type Credentials interface {
	IssueTemporaryPassword(context.Context, string) (string, error)
	DeleteAccountCredential(context.Context, string) error
	PasswordStateFor(string) (bool, bool)
}

// InvitationDelivery sends a temporary password without exposing SMTP errors.
type InvitationDelivery func(ctx context.Context, address, password string, reset bool) (Delivery, string)

// WithInvitations connects the directory to auth and email.
func WithInvitations(credentials Credentials, deliver InvitationDelivery) Option {
	return func(s *Service) { s.credentials = credentials; s.deliver = deliver }
}
