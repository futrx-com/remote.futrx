package service

import (
	"context"
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// Caller is the authenticated identity supplied to project management.
type Caller = coreaccess.Caller

// RegisteredUsers checks whether an account may be added to project membership.
type RegisteredUsers interface {
	IsRegistered(context.Context, string) (bool, error)
}

// Authorizer is the only authorization capability the project service needs.
// The service depends on the permission vocabulary, not on a concrete
// permission service or store.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// projectAuthorizer checks one bound permission for a project.
type projectAuthorizer func(ctx context.Context, id project.ID) error

// PermissionDefinitions declares the permissions this service enforces. The
// composition root registers them. Compatibility baselines preserve existing
// registered-user creation and project-member lifecycle/access behavior.
func PermissionDefinitions() []coreaccess.Definition {
	return []coreaccess.Definition{
		{Key: project.PermissionControlsManage, Description: "Rename and upgrade a project. Deleting it and changing resource limits stay administrator-only.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember, Delegable: true},
		{Key: project.PermissionSecretsManage, Description: "Manage project variables and secrets.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember, Delegable: true},
		{Key: project.PermissionCreate, Description: "Create a project.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopePlatform}, Baseline: coreaccess.BaselineAuthenticated, Delegable: true},
		{
			Key:         project.PermissionLifecycleManage,
			Description: "Start, stop, restart, and repair the network of a project's container.",
			Scopes:      []coreaccess.ScopeKind{coreaccess.ScopeProject},
			Baseline:    coreaccess.BaselineProjectMember,
			Delegable:   true,
		},
		{
			Key:         project.PermissionAccessManage,
			Description: "List, add, and remove the members of a project.",
			Scopes:      []coreaccess.ScopeKind{coreaccess.ScopeProject},
			Baseline:    coreaccess.BaselineProjectMember,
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
func bind(authorizer Authorizer, key coreaccess.Key) projectAuthorizer {
	return func(ctx context.Context, id project.ID) error {
		if !project.ValidID(id) {
			return project.ErrInvalidID
		}
		return authorizer.Require(ctx, coreaccess.Check{
			Permission: key,
			Scope:      coreaccess.ProjectScope(string(id)),
		})
	}
}

// IsPermissionDenied reports an enforcement failure that maps to a forbidden response.
func IsPermissionDenied(err error) bool {
	return errors.Is(err, coreaccess.ErrDenied) || errors.Is(err, coreaccess.ErrActorRequired)
}

// RequireAdmin checks the management operations reserved for administrators.
func RequireAdmin(caller Caller) error {
	if !caller.IsAdmin {
		return project.ErrAdminOnly
	}
	return nil
}
