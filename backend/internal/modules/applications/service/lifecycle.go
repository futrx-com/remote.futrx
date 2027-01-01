package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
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
	futrxApps *futrxApps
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
	previousStatus := inst.Status
	if inst.FutrxAppBuild() != "" && inst.Status == applications.StatusRunning && l.reachable(ctx, inst) {
		// Withdraw the address first. A failed removal leaves the copy stopped.
		if err := l.inventory.saveStatus(ctx, &inst, applications.StatusStopped, ""); err != nil {
			return applications.Instance{}, err
		}
	}
	if err := l.removeInstalled(ctx, application, inst); err != nil {
		l.events.transition(ctx, inst, previousStatus, inst.Status)
		return applications.Instance{}, err
	}
	return inst, nil
}

// reachable reports whether the copy's project runs, and so its app may. A
// copy in a project that is off has nothing to withdraw.
func (l *lifecycle) reachable(ctx context.Context, inst applications.Instance) bool {
	projects, ok := l.projects.(RunningProjects)
	if !ok {
		return true
	}
	running, err := projects.Running(ctx, inst.ProjectID)
	return running || err != nil
}

// removeInstalled also handles a broken package during server removal.
// Its persisted instance still identifies managed files and backend state.
func (l *lifecycle) removeInstalled(ctx context.Context, application Application, inst applications.Instance) error {
	if err := l.teardown(ctx, InstallSpec{Application: application, Instance: inst}); err != nil {
		return err
	}
	if r := l.agent; r != nil && r.Turns != nil {
		// Hold through instance deletion so a late turn cannot recreate a receipt.
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.Private != nil {
			if err := r.Private.RemoveInstance(ctx, inst.ID); err != nil {
				return err
			}
		}
		if err := r.Turns.Remove(ctx, inst.ID); err != nil {
			return err
		}
	}
	return l.inventory.store.Delete(ctx, inst.ID)
}

// teardown removes an instance's footprint: its container side, and its backend
// process and data. Only an explicit uninstall discards managed file edits.
func (l *lifecycle) teardown(ctx context.Context, spec InstallSpec) error {
	application, inst := spec.Application, spec.Instance
	hasTarget := inst.ContainerName != "" && (inst.Scope == applications.ScopeGlobal || len(application.Skills) != 0)
	if application.NeedsContainer() || inst.ContainerBuildVersion != "" || inst.FutrxAppBuild() != "" || inst.ManagedSkills || inst.ServiceName != "" || hasTarget {
		if l.installer == nil {
			return applications.ErrUnavailable
		}
		if err := l.installer.Uninstall(ctx, spec); err != nil {
			return err
		}
	}
	return l.backends.remove(ctx, inst)
}

// transition runs a lifecycle action and records the resulting status.
func (l *lifecycle) transition(ctx context.Context, id string, target applications.InstanceStatus) (View, error) {
	unlock := l.inventory.locks.lock(id)
	defer unlock()
	defer l.futrxApps.release(id)
	view, inst, previousStatus, err := l.transitionLocked(ctx, id, target)
	if err != nil {
		// A FutrX app is recorded as stopped before its server is.
		if inst.ID != "" {
			l.events.transition(ctx, inst, previousStatus, target)
		}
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
	if !needsProvisioning(inst, application) {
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
	if target == applications.StatusStopped && inst.FutrxAppBuild() != "" {
		err := l.stopFutrxApp(ctx, application, &inst)
		return l.inventory.view(inst), inst, previousStatus, err
	}
	if target == applications.StatusRunning {
		if err := prepareUpgradeTarget(ctx, &inst, l.projects); err != nil {
			return View{}, applications.Instance{}, "", err
		}
		if inst.Scope == applications.ScopeProject && l.projects != nil {
			if err := l.projects.EnsureRunning(ctx, inst.ProjectID); err != nil {
				return View{}, applications.Instance{}, "", err
			}
		}
	}
	upgrading := target == applications.StatusRunning && needsUpgrade(inst, application)
	before := inst
	refused := false
	if upgrading {
		if err = l.futrxApps.assign(ctx, &inst, application); err != nil {
			refused = true
		} else {
			err = reconcileInstanceEnv(application, &inst)
		}
	}
	if err == nil {
		err = l.moveContainer(ctx, InstallSpec{Application: application, Instance: inst}, target)
	}
	if err != nil && upgrading {
		err = l.futrxApps.keepPrevious(ctx, application, &inst, before, err)
	}
	message := ""
	if errors.Is(err, applications.ErrFutrxAppRestored) {
		// The previous version runs, so the copy has started and still asks
		// for the upgrade.
		upgrading, message, err = false, err.Error(), nil
	}
	if err != nil {
		// Without an address nothing was changed, and starting can be retried.
		if !refused {
			_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		}
		return View{}, applications.Instance{}, "", err
	}
	// Only record the new version once the install that delivered it has
	// actually run, so a failed start leaves the instance asking for the
	// upgrade again rather than claiming to have it.
	if upgrading {
		recordProvisioning(&inst, application)
	}
	if err := l.backends.move(ctx, application, inst, target); err != nil {
		_ = l.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		return View{}, applications.Instance{}, "", err
	}
	if err := l.inventory.saveStatus(ctx, &inst, target, message); err != nil {
		return View{}, applications.Instance{}, "", err
	}
	return l.inventory.view(inst), inst, previousStatus, nil
}

// stopFutrxApp records the stop before anything else, which closes the app's
// address and keeps it closed across restarts. Only then does it stop the
// backend and the server. A failure leaves the copy stopped with the reason,
// and stopping it again retries.
func (l *lifecycle) stopFutrxApp(ctx context.Context, application Application, inst *applications.Instance) error {
	if err := l.inventory.saveStatus(ctx, inst, applications.StatusStopped, ""); err != nil {
		return err
	}
	// The caller leaving must not interrupt a stop that is already recorded.
	ctx = context.WithoutCancel(ctx)
	err := errors.Join(
		l.backends.move(ctx, application, *inst, applications.StatusStopped),
		l.installer.Stop(ctx, InstallSpec{Application: application, Instance: *inst}),
	)
	if err != nil {
		return errors.Join(err, l.inventory.saveStatus(ctx, inst, applications.StatusStopped, err.Error()))
	}
	return nil
}

// moveContainer applies the container transition before changing the backend
// and recording status. Starting an outdated copy runs installation so stopped
// instances can catch up without being started by package updates.
func (l *lifecycle) moveContainer(ctx context.Context, spec InstallSpec, target applications.InstanceStatus) error {
	if target != applications.StatusRunning {
		return l.installer.Stop(ctx, spec)
	}
	if needsUpgrade(spec.Instance, spec.Application) {
		return l.installer.Install(ctx, spec)
	}
	return l.installer.Start(ctx, spec)
}
