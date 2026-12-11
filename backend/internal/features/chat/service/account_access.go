package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// AccountAccess is implemented by the existing-policy adapter. No account ACL
// or credential material is stored in the chat service.
type AccountAccess interface {
	Resolve(context.Context, harness.ProviderID, string) (string, error)
}

// WithAccountAccess checks that the caller may use the provider account a
// chat selects.
func WithAccountAccess(access AccountAccess) Option {
	return func(s *Service) { s.accountAccess = access }
}
