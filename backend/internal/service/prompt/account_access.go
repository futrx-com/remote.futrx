package prompt

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/service/audit"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

type AccountAccess interface {
	Resolve(context.Context, harness.ProviderID, string) (string, error)
}

func WithAccountAccess(access AccountAccess) Option {
	return func(s *Service) { s.accountAccess = access }
}

// Actor is supplied by the authenticated socket or the stored schedule owner.
// Never elevate scheduled runs to system or trust Actor.IsAdmin for RBAC.
func accountActorContext(ctx context.Context, input StartInput) context.Context {
	ctx = audit.EnsureCaller(ctx, audit.Caller{Actor: audit.Actor{Email: input.Actor.Email, IsAdmin: input.Actor.IsAdmin}})
	return rbac.ContextWithActor(ctx, rbac.UserActor(input.Actor.Email))
}
