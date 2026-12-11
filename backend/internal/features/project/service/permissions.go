package service

import (
	"context"

	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
)

// Authorizer is the only authorization capability the project service needs.
// The service depends on the permission vocabulary, not on a concrete
// permission service or store.
type Authorizer interface {
	Require(ctx context.Context, check permission.Check) error
}

// projectAuthorizer checks one bound permission for a project.
type projectAuthorizer func(ctx context.Context, id ID) error

// PermissionDefinitions declares the permissions this service enforces. The
// composition root registers them. Compatibility baselines preserve existing
// registered-user creation and project-member lifecycle/access behavior.
func PermissionDefinitions() []permission.Definition {
	return []permission.Definition{
		{Key: project.PermissionControlsManage, Description: "Rename and upgrade a project. Deleting it and changing resource limits stay administrator-only.", Scopes: []permission.ScopeKind{permission.ScopeProject}, Baseline: permission.BaselineProjectMember, Delegable: true},
		{Key: project.PermissionSecretsManage, Description: "Read and change project secrets.", Scopes: []permission.ScopeKind{permission.ScopeProject}, Baseline: permission.BaselineProjectMember, Delegable: true},
		{Key: project.PermissionCreate, Description: "Create a project.", Scopes: []permission.ScopeKind{permission.ScopePlatform}, Baseline: permission.BaselineAuthenticated, Delegable: true},
		{
			Key:         project.PermissionLifecycleManage,
			Description: "Start, stop, restart, and repair the network of a project's container.",
			Scopes:      []permission.ScopeKind{permission.ScopeProject},
			Baseline:    permission.BaselineProjectMember,
			Delegable:   true,
		},
		{
			Key:         project.PermissionAccessManage,
			Description: "List, add, and remove the members of a project.",
			Scopes:      []permission.ScopeKind{permission.ScopeProject},
			Baseline:    permission.BaselineProjectMember,
			Delegable:   true,
		},
	}
}

// WithAuthorizer supplies the authorizer that guards the protected entry
// points. Without one the service fails closed: only the explicit system
// actor may call them.
func WithAuthorizer(authorizer Authorizer) Option {
	return func(service *Service) {
		if authorizer != nil {
			service.authorizer = authorizer
		}
	}
}

// bind fixes the authorizer and permission once, leaving the context and
// project ID to each call. It applies the same ID validation as require.
func bind(authorizer Authorizer, key permission.Key) projectAuthorizer {
	return func(ctx context.Context, id ID) error {
		if !ValidID(id) {
			return project.ErrInvalidID
		}
		return authorizer.Require(ctx, permission.Check{
			Permission: key,
			Scope:      permission.ProjectScope(string(id)),
		})
	}
}
