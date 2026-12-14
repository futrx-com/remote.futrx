package service

import (
	"context"
	"errors"
	"sort"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

const (
	// reservedUseAction gates a project installation and reservedHostUseAction
	// a global one. An application opts in by declaring the action.
	reservedUseAction     = "use"
	reservedHostUseAction = "host-use"
)

// Authorizer decides one permission check for the actor carried by the
// context. *coreaccess.Service implements it.
type Authorizer interface {
	Require(ctx context.Context, check coreaccess.Check) error
}

// permissionGate enforces the permissions installed applications declare. It
// is consulted only for applications that declare the relevant action, so an
// application without permissions behaves exactly as it did before. A nil
// *permissionGate, or one without an authorizer, denies whatever it is asked
// about: a declared action that cannot be decided is never granted.
type permissionGate struct {
	authorizer Authorizer
}

func newPermissionGate(authorizer Authorizer) *permissionGate {
	return &permissionGate{authorizer: authorizer}
}

// reservedAction is the action that gates an installation of the given scope.
func reservedAction(instance applications.Instance) (action, scope string) {
	if instance.Scope == applications.ScopeProject {
		return reservedUseAction, applications.PermissionScopeProject
	}
	return reservedHostUseAction, applications.PermissionScopePlatform
}

// declares reports whether application declares action at scope.
func declares(application Application, action, scope string) bool {
	for _, permission := range application.Permissions {
		if permission.Action == action && permission.Scope == scope {
			return true
		}
	}
	return false
}

// checkFor is the check for one declared action of application at the
// installation's scope.
func checkFor(application Application, instance applications.Instance, action string) coreaccess.Check {
	scope := coreaccess.PlatformScope()
	if instance.Scope == applications.ScopeProject {
		scope = coreaccess.ProjectScope(instance.ProjectID)
	}
	return coreaccess.Check{Permission: PermissionKey(application.ID, action), Scope: scope}
}

// gates reports whether the installation is guarded by a reserved action.
func (g *permissionGate) gates(application Application, instance applications.Instance) bool {
	action, scope := reservedAction(instance)
	return declares(application, action, scope)
}

// allowed reports whether the actor carried by ctx may use the installation.
// An installation whose application declares no reserved action of its scope
// is always allowed. Any evaluation error counts as a denial.
func (g *permissionGate) allowed(ctx context.Context, application Application, instance applications.Instance) bool {
	return g.require(ctx, application, instance) == nil
}

// require returns nil when the installation may be used by the actor carried
// by ctx, and an access error marked for the transport otherwise: 401 when
// there is no actor, 403 for a denial or for any failure to decide.
func (g *permissionGate) require(ctx context.Context, application Application, instance applications.Instance) error {
	action, scope := reservedAction(instance)
	if !declares(application, action, scope) {
		return nil
	}
	return g.decide(ctx, checkFor(application, instance, action))
}

// decide runs one check and maps its outcome to an access error.
func (g *permissionGate) decide(ctx context.Context, check coreaccess.Check) error {
	if g == nil || g.authorizer == nil {
		return deniedError()
	}
	err := g.authorizer.Require(ctx, check)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, coreaccess.ErrActorRequired):
		return accessError{err: err, kind: applications.ErrAccessUnauthenticated}
	default:
		// Denials and evaluation failures (an unregistered key, an unsupported
		// scope, an unavailable store) are the same answer to the caller.
		return deniedError()
	}
}

func deniedError() error {
	return accessError{err: errors.New("application permission denied"), kind: applications.ErrAccessDenied}
}

// granted returns the declared actions of application the actor carried by
// ctx holds at the installation's scope, sorted. Only actions whose scope
// matches the installation are evaluated.
func (g *permissionGate) granted(ctx context.Context, application Application, instance applications.Instance) []string {
	if g == nil || g.authorizer == nil {
		return nil
	}
	scope := applications.PermissionScopePlatform
	if instance.Scope == applications.ScopeProject {
		scope = applications.PermissionScopeProject
	}
	var actions []string
	for _, permission := range application.Permissions {
		if permission.Scope != scope {
			continue
		}
		if g.decide(ctx, checkFor(application, instance, permission.Action)) == nil {
			actions = append(actions, permission.Action)
		}
	}
	sort.Strings(actions)
	return actions
}
