package tests

import (
	"context"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// Existing credential lifecycle tests explicitly allow access; policy tests
// inject real RBAC or a denying authorizer instead.
type claudeAllowAccountUse struct{}

func (claudeAllowAccountUse) Require(context.Context, rbac.Check) error { return nil }

// claudeDenyAccountUse refuses every permission check.
type claudeDenyAccountUse struct{}

func (claudeDenyAccountUse) Require(context.Context, rbac.Check) error { return rbac.ErrDenied }
