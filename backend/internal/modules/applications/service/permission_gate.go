package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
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

	// logged remembers when each distinct evaluation failure was last logged,
	// so a failing store is one line per interval rather than one per request.
	mu     sync.Mutex
	logged map[string]time.Time
	// now is the clock the limiter reads; nil means time.Now.
	now func() time.Time
}

// newPermissionGate returns a gate that decides with authorizer.
func newPermissionGate(authorizer Authorizer) *permissionGate {
	return &permissionGate{authorizer: authorizer}
}

// reservedAction is the action that gates an installation of the given scope.
func reservedAction(instance applications.Instance) (action, scope string) {
	if instance.Scope == applications.ScopeProject {
		return applications.ReservedActionProjectUse, applications.PermissionScopeProject
	}
	return applications.ReservedActionPlatformUse, applications.PermissionScopePlatform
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
	case errors.Is(err, coreaccess.ErrDenied):
		return deniedError()
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		// The caller went away; that is not a permission problem.
		return deniedError()
	default:
		// Evaluation failures (an unregistered key, an unsupported scope, an
		// unavailable store) are answered like a denial but are operator
		// problems, so they are logged. Plain denials are not.
		g.logEvaluationFailure(check, err)
		return deniedError()
	}
}

// logEvaluationFailure logs one evaluation failure with the permission key
// and scope it was for, at most once per interval for the same failure. The
// error is quoted so control characters cannot split a journal line.
func (g *permissionGate) logEvaluationFailure(check coreaccess.Check, err error) {
	text := err.Error()
	if len(text) > applications.MaxLoggedErrorBytes {
		text = text[:applications.MaxLoggedErrorBytes] + "..."
	}
	line := fmt.Sprintf("applications: permission evaluation failed: permission=%s scope=%s project=%q error=%q",
		check.Permission, check.Scope.Kind, check.Scope.ID, text)
	now := time.Now
	if g.now != nil {
		now = g.now
	}
	at := now()
	g.mu.Lock()
	defer g.mu.Unlock()
	if last, ok := g.logged[line]; ok && at.Sub(last) < applications.EvaluationLogInterval {
		return
	}
	if g.logged == nil {
		g.logged = make(map[string]time.Time)
	}
	if len(g.logged) >= applications.MaxLoggedFailures {
		for key, last := range g.logged {
			if at.Sub(last) >= applications.EvaluationLogInterval {
				delete(g.logged, key)
			}
		}
		if len(g.logged) >= applications.MaxLoggedFailures {
			g.logged = make(map[string]time.Time)
		}
	}
	g.logged[line] = at
	log.Print(line)
}

// deniedError is the access error every refusal is answered with.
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
