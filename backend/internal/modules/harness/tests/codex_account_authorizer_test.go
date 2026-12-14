package tests

import (
	"context"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// codexAllowAccountUse allows every account check. Existing credential
// lifecycle tests explicitly allow access; policy tests inject real RBAC or a
// denying authorizer instead.
type codexAllowAccountUse struct{}

func (codexAllowAccountUse) Require(context.Context, rbac.Check) error { return nil }
