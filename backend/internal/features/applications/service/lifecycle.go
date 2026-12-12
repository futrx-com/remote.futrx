package service

import (
	"context"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// lifecycle moves installed copies between running and stopped, changes
// their port, and tears them down: the container half through the Installer,
// the backend half through the backend runner. Every change runs under the
// instance's lock and is published while the lock is still held.
type lifecycle struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	backends  *backendRunner
	events    *lifecycleEvents
	agent     *agentRuntime
}

// setPort changes the external host port of an instance.
func (l *lifecycle) setPort(ctx context.Context, id string, port int) (View, error) {
	if port < 1 || port > 65535 {
		return View{}, applications.ErrPortRange
	}
	unlock := l.inventory.locks.lock(id)
	defer unlock()

	inst, application, err := l.inventory.load(ctx, id)
	if err != nil {
		return View{}, err
	}
	if !application.NeedsPort() {
		return View{}, fmt.Errorf("%w: %s has no port", applications.ErrNotSupported, application.ID)
	}
	if port != inst.ExternalPort {
		taken, err := l.inventory.reservedPorts(ctx)
		if err != nil {
			return View{}, err
		}
		delete(taken, inst.ExternalPort) // our own current port is fine to keep
		if taken[port] {
			return View{}, fmt.Errorf("%w: port %d already in use", applications.ErrPortRange, port)
		}
		inst.ExternalPort = port
	}
	inst.UpdatedAt = l.inventory.now()
	spec := InstallSpec{Application: application, Instance: inst}
	if err := l.installer.Expose(ctx, spec); err != nil {
		return View{}, err
	}
	if err := l.inventory.store.Put(ctx, inst); err != nil {
		return View{}, err
	}
	return l.inventory.view(inst), nil
}

// uninstall removes an instance and everything it left behind.
func (l *lifecycle) uninstall(ctx context.Context, id string) error {
	unlock := l.inventory.locks.lock(id)
	defer unlock()
	inst, err := l.uninstallLocked(ctx, id)
	if err != nil {
		return err
	}
	l.events.uninstalled(ctx, inst)
	return nil
}

// uninstallLocked tears down one installed copy while its instance lock is
// held. The caller publishes before releasing the lock so committed lifecycle
// events preserve the same per-instance order as their state transitions.
func (l *lifecycle) uninstallLocked(ctx context.Context, id string) (applications.Instance, error) {
	inst, application, err := l.inventory.load(ctx, id)
	if err != nil {
		return applications.Instance{}, err
	}
	if err := l.teardown(ctx, application, inst); err != nil {
		return applications.Instance{}, err
	}
	if err := l.inventory.store.Delete(ctx, id); err != nil {
		return applications.Instance{}, err
	}
	if r := l.agent; r != nil && r.Turns != nil {
		r.mu.Lock()
		err := r.Turns.Remove(ctx, id)
		r.mu.Unlock()
		if err != nil {
			return applications.Instance{}, err
		}
	}
	return inst, nil
}

// teardown removes an instance's footprint: its container side, and its backend
// process and data. Uninstalling and retrying a failed install share it, so
// both leave exactly the same state behind.
func (l *lifecycle) teardown(ctx context.Context, application Application, inst applications.Instance) error {
	if application.NeedsContainer() {
		if l.installer == nil {
			return applications.ErrUnavailable
		}
		if err := l.installer.Uninstall(ctx, InstallSpec{Application: application, Instance: inst}); err != nil {
			return err
		}
	}
	return l.backends.remove(ctx, application, inst)
}

// transition runs a lifecycle action and records the resulting status.
func (l *lifecycle) transition(ctx context.Context, id string, target applications.InstanceStatus) (View, error) {
	unlock := l.inventory.locks.lock(id)
	defer unlock()
	view, inst, previousStatus, err := l.transitionLocked(ctx, id, target)
	if err != nil {
		return View{}, err
	}
	l.events.transition(ctx, inst, previousStatus, target)
	return view, nil
}

// transitionLocked performs the state change while its instance lock is held.
// The returned event data is published while the caller still holds it.
func (l *lifecycle) transitionLocked(
	ctx context.Context,
	id string,
	target applications.InstanceStatus,
) (View, applications.Instance, applications.InstanceStatus, error) {
	inst, application, err := l.inventory.load(ctx, id)
	if err != nil {
		return View{}, applications.Instance{}, "", err
	}
	// Error records are failed install attempts, not stopped installations. They
	// can only be retried through Install (which first tears down the partial
	// attempt) or explicitly uninstalled. Treating one as stopped can hand an
	// empty legacy container name to LXD and, more importantly, skips the
	// cleanup-and-recreate contract of Retry.
	if inst.Status == applications.StatusError || inst.Status == applications.StatusInstalling {
		return View{}, applications.Instance{}, "", fmt.Errorf(
			"%w: %s instances must be retried or uninstalled", applications.ErrInvalidState, inst.Status)
	}
	previousStatus := inst.Status
	// An application without infrastructure may be purely a record: stopped
	// means the SPA no longer loads its extension. If it has a backend, the
	// backend process and record move together.
	if !application.NeedsContainer() {
		if err := l.backends.move(ctx, application, inst, target); err != nil {
			_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
			return View{}, applications.Instance{}, "", err
		}
		if err := l.inventory.saveStatus(ctx, &inst, target, ""); err != nil {
			return View{}, applications.Instance{}, "", err
		}
		return l.inventory.view(inst), inst, previousStatus, nil
	}
	if l.installer == nil {
		return View{}, applications.Instance{}, "", applications.ErrUnavailable
	}
	if inst.Scope == applications.ScopeProject && l.projects != nil && target == applications.StatusRunning {
		if err := l.projects.EnsureRunning(ctx, inst.ProjectID); err != nil {
			return View{}, applications.Instance{}, "", err
		}
	}
	upgrading := target == applications.StatusRunning && needsUpgrade(inst, application)
	if upgrading {
		if err := reconcileInstanceEnv(application, &inst); err != nil {
			_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
			return View{}, applications.Instance{}, "", err
		}
	}
	if err := l.moveContainer(ctx, InstallSpec{Application: application, Instance: inst}, target); err != nil {
		_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		return View{}, applications.Instance{}, "", err
	}
	// Only record the new version once the install that delivered it has
	// actually run, so a failed start leaves the instance asking for the
	// upgrade again rather than claiming to have it.
	if upgrading {
		inst.ApplicationVersion = application.Version
		inst.ContainerBuildVersion = application.containerBuildVersion()
	}
	if err := l.backends.move(ctx, application, inst, target); err != nil {
		_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		return View{}, applications.Instance{}, "", err
	}
	if err := l.inventory.saveStatus(ctx, &inst, target, ""); err != nil {
		return View{}, applications.Instance{}, "", err
	}
	return l.inventory.view(inst), inst, previousStatus, nil
}

// moveContainer applies the requested lifecycle state to the container half
// of an application. The transition workflow deliberately runs this before moving a
// backend and recording the final status.
//
// Starting an instance whose application has moved on installs rather than starts.
// An upload upgrades the copies that are running and leaves stopped ones
// alone — bringing an app back up is not something an upload should decide —
// so this is where a stopped copy catches up, at the moment its owner asks for
// it. It is also how a built-in application upgraded by a Remote release reaches an
// app that was down when the release landed.
func (l *lifecycle) moveContainer(ctx context.Context, spec InstallSpec, target applications.InstanceStatus) error {
	if target != applications.StatusRunning {
		return l.installer.Stop(ctx, spec)
	}
	if needsUpgrade(spec.Instance, spec.Application) {
		return l.installer.Install(ctx, spec)
	}
	return l.installer.Start(ctx, spec)
}
