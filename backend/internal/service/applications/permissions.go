package applications

import (
	"context"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/audit"
)

// WithWorkspaceAccess supplies the checks that guard opening the IDE,
// terminal, and file manager. Without it the IDE admits only the system actor
// and the terminal and file manager are denied.
func WithWorkspaceAccess(access *workspaceaccessservice.Service) Option {
	return func(s *Service) { s.workspaceAccess = access }
}

// RequireWebAccess guards current application launch, direct HTTP and WebSocket
// admission. Instance identity comes from the store, never a forwarded header.
func (s *Service) RequireWebAccess(ctx context.Context, instanceID string) (resultErr error) {
	instance, ok, err := s.store.Get(ctx, instanceID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	if s.audit != nil && (instance.ApplicationID == "code-server" || instance.ApplicationID == "terminal" || instance.ApplicationID == "file-manager") {
		defer func() {
			entry := audit.Success("workspace.application.open", audit.Target{Type: audit.TargetProject, ID: instance.ProjectID}, audit.Meta{"applicationId": instance.ApplicationID, "instanceId": instance.ID})
			entry.OK = resultErr == nil
			if resultErr != nil {
				entry.Error = "workspace access denied"
			}
			if actor, ok := rbac.ActorFromContext(ctx); ok {
				entry.Actor = audit.Actor{Email: actor.Email}
			}
			s.audit.Record(ctx, entry)
		}()
	}
	switch instance.ApplicationID {
	case "code-server":
		if instance.Scope != ScopeProject {
			return rbac.ErrDenied
		}
		return s.workspaceAccess.RequireIDE(ctx, instance.ProjectID)
	case "terminal":
		if instance.Scope != ScopeProject {
			return rbac.ErrDenied
		}
		return s.workspaceAccess.RequireTool(ctx, workspaceaccess.Terminal, instance.ProjectID)
	case "file-manager":
		// A project copy needs the project's files permission; an instance
		// outside any project falls back to the host files permission.
		return s.workspaceAccess.RequireTool(ctx, workspaceaccess.Files, instance.ProjectID)
	}
	return nil
}

func WithAudit(recorder audit.Recorder) Option { return func(s *Service) { s.audit = recorder } }
