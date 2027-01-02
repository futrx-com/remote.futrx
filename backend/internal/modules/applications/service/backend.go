package service

import (
	"context"
	"fmt"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// ApplicationMail operates on project mailboxes. The host supplies the
// installation's project and application ID and the signed-in actor.
type ApplicationMail interface {
	ApplicationMail(ctx context.Context, projectID, appID string, in api.MailRequest) (api.MailResult, error)
}

// backendRunner decides when an instance's Go backend runs and who may call
// it; the BackendHost it holds owns the processes. Without a host every
// backend call reports the module unavailable and lifecycle work skips the
// backend half.
type backendRunner struct {
	lookups   projectLookups
	host      BackendHost
	mail      ApplicationMail
	secrets   ApplicationSecrets
	inventory *inventory
	// permissions enforces the project-use and platform-use actions an
	// application declares and computes the actions stamped on the caller.
	permissions *permissionGate
	// audit records the calls the permission gate refuses.
	audit coreaudit.Recorder
}

// surfaceKey carries which entry point a backend call came through.
type surfaceKey struct{}

// BackendInstance identifies one running backend an extension may address. An
// application installed both globally and in a project has one process for each, so
// the SPA needs the instance, not just the application, to call the right one.
type BackendInstance struct {
	InstanceID string             `json:"instanceId"`
	Scope      applications.Scope `json:"scope"`
	ProjectID  string             `json:"projectId,omitempty"`
}

// BackendDescriptor is what an instance's backend reports about itself, plus
// the identity of the instance serving it.
type BackendDescriptor struct {
	InstanceID    string         `json:"instanceId"`
	ApplicationID string         `json:"applicationId"`
	Descriptor    api.Descriptor `json:"descriptor"`
	Access        BackendAccess  `json:"access"`
	TimeoutMS     int            `json:"timeoutMs"`
}

// describe starts the instance's backend if needed and returns what it says
// about itself, including the routes an extension may call.
func (r *backendRunner) describe(ctx context.Context, id string, caller api.Caller) (BackendDescriptor, error) {
	unlock := r.inventory.locks.rlock(id)
	defer unlock()

	instance, application, _, err := r.instance(ctx, id, caller, "describe")
	if err != nil {
		return BackendDescriptor{}, err
	}
	ctx, cancel := backendDeadline(ctx, application)
	defer cancel()

	descriptor, err := r.host.Ensure(ctx, instance)
	if err != nil {
		return BackendDescriptor{}, err
	}
	return BackendDescriptor{
		InstanceID:    instance.ID,
		ApplicationID: instance.ApplicationID,
		Descriptor:    descriptor,
		Access:        application.Audience(),
		TimeoutMS:     application.Timeout(),
	}, nil
}

// call forwards one request to an instance's backend as caller.
func (r *backendRunner) call(ctx context.Context, id string, request api.Request, caller api.Caller) (api.Response, error) {
	unlock := r.inventory.locks.rlock(id)
	defer unlock()

	instance, application, granted, err := r.instance(ctx, id, caller, "call")
	if err != nil {
		return api.Response{}, err
	}
	// The grants are decided here and overwrite whatever the request carried.
	caller.Permissions = granted
	request.Caller = caller

	ctx, cancel := backendDeadline(ctx, application)
	defer cancel()

	request = request.WithMail(nil)
	if application.Mail || application.Secrets {
		actor, ok := coreaccess.ActorFromContext(ctx)
		if !ok || actor.IsSystem() || actor.Email != coreaccess.NormalizeEmail(caller.Email) ||
			r.mail == nil || request.Agent != nil && (!application.AgentTools || request.Agent.Background) ||
			instance.Scope != string(applications.ScopeProject) || instance.ProjectID == "" ||
			!caller.Can(applications.ReservedActionProjectUse) {
			return api.Response{}, applications.ErrBackendAccess
		}
		mail := r.mailFor(ctx, instance, request)
		request = request.WithMail(mail)
		if application.Secrets && request.Agent == nil {
			if r.secrets == nil {
				return api.Response{}, applications.ErrBackendAccess
			}
			request = request.WithSecrets(&requestSecrets{
				ctx: ctx, vault: r.secrets, project: instance.ProjectID, app: instance.ApplicationID,
				post: request.Method == "POST", mail: mail,
			})
		}
	}
	request.Project = nil
	if application.ProjectDirectory {
		request.Project, err = r.lookups.resolve(ctx, instance, request)
		if err != nil {
			return api.Response{}, err
		}
	}
	response, err := r.host.Call(ctx, instance, request)
	if err != nil {
		return api.Response{}, err
	}
	if response.Status == 0 {
		response.Status = 200
	}
	return response, nil
}

// mailFor binds identity and permissions to the server's request. The
// application may shorten its deadline but cannot prolong or reuse the grant.
func (r *backendRunner) mailFor(ctx context.Context, instance api.Instance, request api.Request) api.Mail {
	interactive := request.Agent == nil && request.Method == "POST"
	canSend := interactive && request.Caller.Can("send")
	canMove := request.Method == "POST" && request.Caller.Can("organize")
	return api.MailFunc(func(call context.Context, in api.MailRequest) (api.MailResult, error) {
		switch in.Action {
		case "accounts", "list", "thread":
		case "message":
			if !interactive {
				return api.MailResult{}, api.ErrMailUnavailable
			}
		case "archive", "trash":
			if !canMove || in.Action == "trash" && !interactive {
				return api.MailResult{}, api.ErrMailUnavailable
			}
		case "send":
			if !canSend {
				return api.MailResult{}, api.ErrMailUnavailable
			}
		default:
			return api.MailResult{}, api.ErrMailUnavailable
		}
		if ctx.Err() != nil || call.Err() != nil {
			return api.MailResult{}, api.ErrMailUnavailable
		}
		bounded, cancel := context.WithCancel(ctx)
		defer cancel()
		stop := context.AfterFunc(call, cancel)
		defer stop()
		result, err := r.mail.ApplicationMail(bounded, instance.ProjectID, instance.ApplicationID, in)
		if err != nil {
			return api.MailResult{}, api.ErrMailUnavailable
		}
		return result, nil
	})
}

// instance resolves an instance to a runnable backend, enforcing every
// precondition a call has: the application ships one, the app is running, and the
// caller is allowed to reach it. It also returns the declared actions the
// caller holds on the installation.
func (r *backendRunner) instance(
	ctx context.Context,
	id string,
	caller api.Caller,
	operation string,
) (api.Instance, ApplicationBackend, []string, error) {
	if r.host == nil {
		return api.Instance{}, ApplicationBackend{}, nil, applications.ErrUnavailable
	}
	instance, application, err := r.inventory.load(ctx, id)
	if err != nil {
		return api.Instance{}, ApplicationBackend{}, nil, err
	}
	if application.Backend == nil {
		return api.Instance{}, ApplicationBackend{}, nil, fmt.Errorf("%w: %s", applications.ErrNoBackend, application.ID)
	}
	if instance.Status != applications.StatusRunning {
		return api.Instance{}, ApplicationBackend{}, nil, fmt.Errorf("%w: %s", applications.ErrNotRunning, instance.ID)
	}
	if application.Backend.Audience() == applications.BackendAccessAdmin && !caller.IsAdmin {
		err := fmt.Errorf("%w: %s", applications.ErrBackendAccess, application.ID)
		r.auditDenied(ctx, application, instance, operation, "backend-access", err)
		return api.Instance{}, ApplicationBackend{}, nil, err
	}
	if err := r.permissions.require(ctx, application, instance); err != nil {
		r.auditDenied(ctx, application, instance, operation, "permission", err)
		return api.Instance{}, ApplicationBackend{}, nil, err
	}
	return backendInstanceDetails(application, instance), *application.Backend, r.permissions.granted(ctx, application, instance), nil
}

// start brings up an instance's backend, if it has one. An application with no
// backend, or a server with no backend host, is a no-op rather than an error, so
// the ordinary install path does not have to ask first.
func (r *backendRunner) start(ctx context.Context, application Application, instance applications.Instance) error {
	if application.Backend == nil || r.host == nil {
		return nil
	}
	ReportInstallProgress(ctx, "backend", "Preparing the application backend")
	ctx, cancel := context.WithTimeout(ctx, applications.BackendStartTimeout)
	defer cancel()
	if _, err := r.host.Ensure(ctx, backendInstanceDetails(application, instance)); err != nil {
		return fmt.Errorf("start backend: %w", err)
	}
	return nil
}

// stop terminates an instance's backend process, keeping its data.
func (r *backendRunner) stop(ctx context.Context, application Application, instance applications.Instance) error {
	if application.Backend == nil || r.host == nil {
		return nil
	}
	return r.host.Stop(ctx, instance.ID)
}

// remove terminates an instance's backend and discards its data
// directory. The current release may have dropped the original backend.
func (r *backendRunner) remove(ctx context.Context, instance applications.Instance) error {
	if r.host == nil {
		return nil
	}
	return r.host.Remove(ctx, instance.ID)
}

// move brings an instance's backend in line with the status it is
// transitioning to.
func (r *backendRunner) move(ctx context.Context, application Application, instance applications.Instance, target applications.InstanceStatus) error {
	if target == applications.StatusRunning {
		return r.start(ctx, application, instance)
	}
	return r.stop(ctx, application, instance)
}

// restore restores an already-running installation after a host restart
// or child crash.
func (r *backendRunner) restore(ctx context.Context, id string) error {
	unlock := r.inventory.locks.rlock(id)
	defer unlock()
	instance, application, err := r.inventory.load(ctx, id)
	if err != nil {
		return err
	}
	if instance.Status != applications.StatusRunning {
		return applications.ErrNotRunning
	}
	return r.start(ctx, application, instance)
}

// backendDeadline bounds one backend call. A backend is a separate process the
// request goroutine waits on; without this, a backend that never answers holds
// the connection open forever.
func backendDeadline(ctx context.Context, application ApplicationBackend) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, time.Duration(application.Timeout())*time.Millisecond)
}

// backendCaller is the caller a backend is told about: who is signed in and
// whether they administer the server.
func backendCaller(caller coreaccess.Caller) api.Caller {
	return api.Caller{Email: caller.Email, IsAdmin: caller.IsAdmin}
}

// backendInstanceDetails is the instance as the backend host and the backend
// see it.
func backendInstanceDetails(application Application, instance applications.Instance) api.Instance {
	return api.Instance{
		ID:                 instance.ID,
		ApplicationID:      instance.ApplicationID,
		ApplicationName:    application.Name,
		ApplicationVersion: application.Version,
		AgentTurns:         application.Backend != nil && application.Backend.AgentTurns,
		Publishers:         application.Publishers,
		Subscriptions:      application.Subscriptions,
		Service:            application.ServiceName(),
		Scope:              string(instance.Scope),
		ProjectID:          instance.ProjectID,
		ContainerName:      instance.ContainerName,
		InternalPort:       instance.InternalPort,
		ExternalPort:       instance.ExternalPort,
		Env:                instance.Env,
	}
}

// withSurface marks ctx as a backend call made through surface, for the audit
// entry of a refused call.
func withSurface(ctx context.Context, surface string) context.Context {
	return context.WithValue(ctx, surfaceKey{}, surface)
}

// auditDenied records a backend describe or call that was refused, by the
// reserved-action gate (reason "permission") or by backend.access (reason
// "backend-access"). A missing actor is recorded with an empty actor. Allowed calls are not recorded.
func (r *backendRunner) auditDenied(ctx context.Context, application Application, instance applications.Instance, operation, reason string, err error) {
	if r.audit == nil {
		return
	}
	surface, _ := ctx.Value(surfaceKey{}).(string)
	if surface == "" {
		surface = "backend"
	}
	entry := coreaudit.Result(coreaudit.ActionApplicationBackendDenied,
		coreaudit.Target{Type: coreaudit.TargetApplication, ID: application.ID},
		coreaudit.Meta{"applicationId": application.ID, "instanceId": instance.ID, "scope": string(instance.Scope), "surface": surface, "operation": operation, "reason": reason},
		err)
	if instance.Scope == applications.ScopeProject {
		entry.ProjectID = instance.ProjectID
		entry.Meta["projectId"] = instance.ProjectID
	}
	if actor, ok := coreaccess.ActorFromContext(ctx); ok {
		entry.Actor = coreaudit.Actor{Email: actor.Email}
	}
	r.audit.Record(ctx, entry)
}
