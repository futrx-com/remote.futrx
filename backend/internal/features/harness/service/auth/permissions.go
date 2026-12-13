package auth

import (
	"context"
	"errors"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// AccountAuthorizer checks a permission for the actor carried by a context,
// returning nil when it is granted and an error such as rbac.ErrDenied when
// not. The access policy service implements it.
type AccountAuthorizer interface {
	Require(context.Context, rbac.Check) error
}

// PermissionDefinitions returns the permissions this package checks: managing
// provider accounts (platform-wide, admins by default) and using a saved
// provider account or the default host login (per account, delegable, nobody by
// default).
func PermissionDefinitions() []rbac.Definition {
	return []rbac.Definition{
		{Key: PermissionAccountsManage, Description: "Manage provider accounts and inspect raw login status.", Scopes: []rbac.ScopeKind{rbac.ScopePlatform}, Baseline: rbac.BaselineAdmin},
		{Key: PermissionAccountUse, Description: "Use a saved provider account or its default host login.", Scopes: []rbac.ScopeKind{rbac.ScopeProviderAccount}, Baseline: rbac.BaselineNone, Delegable: true},
	}
}

// RequireAccountUse checks that the caller in ctx may use provider's saved
// account accountID, or its default host login when accountID is empty. A nil
// authorizer denies.
func RequireAccountUse(ctx context.Context, authorizer AccountAuthorizer, provider service.ProviderID, accountID string) error {
	if authorizer == nil {
		return rbac.ErrDenied
	}
	return authorizer.Require(ctx, rbac.Check{Permission: PermissionAccountUse, Scope: rbac.ProviderAccountScope(string(provider), accountID)})
}

// RequireAccountManagement checks that the caller in ctx may manage provider
// accounts. A nil authorizer denies.
func RequireAccountManagement(ctx context.Context, authorizer AccountAuthorizer) error {
	if authorizer == nil {
		return rbac.ErrDenied
	}
	return authorizer.Require(ctx, rbac.Check{Permission: PermissionAccountsManage, Scope: rbac.PlatformScope()})
}

// IsPermissionDenied reports whether err refused the caller: a permission
// check denied them, or there was no actor to check. Transport answers 403
// for it without importing core/access.
func IsPermissionDenied(err error) bool {
	return errors.Is(err, rbac.ErrDenied) || errors.Is(err, rbac.ErrActorRequired)
}

// IsAuthenticationRequired reports whether err refused a permission check
// made without a signed-in actor. Transport answers 401 for it.
func IsAuthenticationRequired(err error) bool {
	return errors.Is(err, rbac.ErrActorRequired)
}
