package service

import (
	"context"
	"errors"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
)

// webAccess guards opening the workspace applications: the IDE
// (code-server), the terminal, and the file manager. They are recognised by
// application id and checked against the workspace access permissions of the
// actor carried by the context; every other application is open to whoever
// reached its route. Each decision on a workspace application is audited.
type webAccess struct {
	store           Store
	registry        Registry
	audit           coreaudit.Recorder
	workspaceAccess *workspaceaccessservice.Service
	permissions     *permissionGate
}

// accessError is a permission failure marked with the feature error the
// transport answers it with. Its message is the permission error's own.
type accessError struct {
	err  error
	kind error
}

// require guards current application launch, direct HTTP and WebSocket
// admission. Instance identity comes from the store, never a forwarded header.
func (s *webAccess) require(ctx context.Context, instanceID string) (resultErr error) {
	instance, ok, err := s.store.Get(ctx, instanceID)
	if err != nil {
		return err
	}
	if !ok {
		return applications.ErrNotFound
	}
	builtin := instance.ApplicationID == "code-server" || instance.ApplicationID == "terminal" || instance.ApplicationID == "file-manager"
	var declared Application
	gated := false
	if !builtin {
		// An installation whose application the catalog cannot name may be one
		// whose permissions were just removed; admitting it would fail open.
		if s.registry == nil {
			return applications.ErrNotFound
		}
		application, found := s.registry.Get(instance.ApplicationID)
		if !found {
			return applications.ErrNotFound
		}
		declared, gated = application, s.permissions.gates(application, instance)
	}
	if s.audit != nil && (builtin || gated) {
		event := coreaudit.ActionWorkspaceApplicationOpen
		if gated {
			event = coreaudit.ActionApplicationOpen
		}
		defer func() {
			entry := coreaudit.Success(event, openTarget(instance), coreaudit.Meta{"applicationId": instance.ApplicationID, "instanceId": instance.ID, "scope": string(instance.Scope)})
			entry.OK = resultErr == nil
			if resultErr != nil {
				entry.Error = "workspace access denied"
				if gated {
					entry.Error = "application access denied"
				}
			}
			if actor, ok := coreaccess.ActorFromContext(ctx); ok {
				entry.Actor = coreaudit.Actor{Email: actor.Email}
			}
			s.audit.Record(ctx, entry)
		}()
	}
	switch instance.ApplicationID {
	case "code-server":
		if instance.Scope != applications.ScopeProject {
			return coreaccess.ErrDenied
		}
		return s.workspaceAccess.RequireIDE(ctx, instance.ProjectID)
	case "terminal":
		if instance.Scope != applications.ScopeProject {
			return coreaccess.ErrDenied
		}
		return s.workspaceAccess.RequireTool(ctx, workspaceaccess.Terminal, instance.ProjectID)
	case "file-manager":
		// A project copy needs the project's files permission; an instance
		// outside any project falls back to the host files permission.
		return s.workspaceAccess.RequireTool(ctx, workspaceaccess.Files, instance.ProjectID)
	}
	if gated {
		return s.permissions.require(ctx, declared, instance)
	}
	return nil
}

// openTarget is the audit target of opening an installation: the project for a
// project installation, the application for a global one, which has no
// project to name.
func openTarget(instance applications.Instance) coreaudit.Target {
	if instance.Scope == applications.ScopeProject && instance.ProjectID != "" {
		return coreaudit.Target{Type: coreaudit.TargetProject, ID: instance.ProjectID}
	}
	return coreaudit.Target{Type: coreaudit.TargetApplication, ID: instance.ApplicationID}
}

// classifyAccessError marks a workspace access failure with the feature's
// access error for its kind, keeping its message. Other errors are returned
// unchanged.
func classifyAccessError(err error) error {
	var kind error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, coreaccess.ErrActorRequired):
		kind = applications.ErrAccessUnauthenticated
	case errors.Is(err, coreaccess.ErrDenied):
		kind = applications.ErrAccessDenied
	case errors.Is(err, coreaccess.ErrRoleNotFound):
		kind = applications.ErrAccessNotFound
	case errors.Is(err, coreaccess.ErrRoleInUse):
		kind = applications.ErrAccessConflict
	case errors.Is(err, coreaccess.ErrInvalidRole),
		errors.Is(err, coreaccess.ErrInvalidScope),
		errors.Is(err, coreaccess.ErrInvalidEffect),
		errors.Is(err, coreaccess.ErrUnknownPermission),
		errors.Is(err, coreaccess.ErrUserNotRegistered):
		kind = applications.ErrAccessInvalid
	default:
		return err
	}
	return accessError{err: err, kind: kind}
}

// Error returns the permission error's message.
func (e accessError) Error() string { return e.err.Error() }

// Unwrap exposes both the permission error and the feature error marking it.
func (e accessError) Unwrap() []error { return []error{e.err, e.kind} }
