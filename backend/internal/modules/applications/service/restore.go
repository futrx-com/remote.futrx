package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// ProjectAppState describes what the installer found in a running workspace.
type ProjectAppState struct {
	Installed bool
	Healthy   bool
}

// ProjectAppInspector checks a current copy without stopping it or changing
// its files. Only an existing installation can substantiate a legacy error.
type ProjectAppInspector interface {
	InspectProjectApp(context.Context, InstallSpec) (ProjectAppState, error)
}

// restorer reconciles installed applications against a ready container.
// It never asks the project to start, which would reenter project recovery.
type restorer struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	backends  *backendRunner
	events    *lifecycleEvents
	futrxApps *futrxApps
}

// project reconciles eligible copies independently. Online callers report
// failures here without failing project startup. The offline updater waits
// for the same work and receives the combined result.
func (r *restorer) project(ctx context.Context, projectID string, replaced bool) error {
	instances, err := r.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		return err
	}
	var failures []error
	for _, snapshot := range instances {
		if err := ctx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		if snapshot.Status == applications.StatusStopped && snapshot.FutrxAppBuild() != "" {
			if err := r.keepStopped(ctx, snapshot.ID); err != nil {
				failures = append(failures, fmt.Errorf("keep application %s stopped: %w", snapshot.ApplicationID, err))
			}
			continue
		}
		if snapshot.Status != applications.StatusRunning && snapshot.Status != applications.StatusError {
			continue
		}
		err := r.instance(ctx, snapshot.ID, replaced)
		if errors.Is(err, applications.ErrUnknownApplication) {
			// An archived source has no executable to restore. Keep reporting
			// unrelated missing or damaged releases to the workspace updater.
			if c, ok := r.inventory.registry.(*Catalog); ok && slices.Contains(c.LegacySources(), snapshot.ApplicationID) {
				continue
			}
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("restore application %s: %w", snapshot.ApplicationID, err))
		}
	}
	return errors.Join(failures...)
}

// keepStopped finishes a stop that an earlier failure, or a container that was
// not running, left incomplete.
func (r *restorer) keepStopped(ctx context.Context, instanceID string) error {
	unlock, acquired := r.inventory.locks.tryLock(instanceID)
	if !acquired {
		return nil
	}
	defer unlock()
	inst, app, err := r.inventory.load(ctx, instanceID)
	if err != nil || inst.Status != applications.StatusStopped || r.installer == nil {
		return err
	}
	if err := r.installer.Stop(ctx, InstallSpec{Application: app, Instance: inst}); err != nil {
		if ctx.Err() != nil {
			return err
		}
		return errors.Join(err, r.inventory.saveStatus(ctx, &inst, applications.StatusStopped, err.Error()))
	}
	if inst.Error == "" {
		return nil
	}
	return r.inventory.saveStatus(ctx, &inst, applications.StatusStopped, "")
}

// instance rechecks intent under the instance lock. A concurrent lifecycle
// operation owns its copy and may itself be waiting for the project lock.
func (r *restorer) instance(ctx context.Context, instanceID string, replaced bool) error {
	unlock, acquired := r.inventory.locks.tryLock(instanceID)
	if !acquired {
		return nil
	}
	defer unlock()
	defer r.futrxApps.release(instanceID)
	inst, app, err := r.inventory.load(ctx, instanceID)
	if err != nil {
		return err
	}
	if !needsProvisioning(inst, app) {
		return nil
	}
	upgrade := needsUpgrade(inst, app)
	previous := inst.Status
	legacy := previous == applications.StatusError && !inst.RecoveryPending && !upgrade
	if previous != applications.StatusRunning && previous != applications.StatusError {
		return nil
	}
	if legacy && !interruptedCommand(inst.Error) {
		return nil
	}
	if err := resolveProjectTarget(ctx, &inst, r.projects); err != nil {
		if legacy {
			return err
		}
		return r.failed(ctx, &inst, err)
	}
	reinstall := replaced || upgrade
	if !reinstall || legacy {
		if inspector, ok := r.installer.(ProjectAppInspector); ok {
			state, err := inspector.InspectProjectApp(ctx, InstallSpec{Application: app, Instance: inst})
			if err != nil {
				return err
			}
			if legacy && !state.Installed {
				return nil
			}
			if state.Healthy && !reinstall {
				// A message is left from an update that is no longer offered.
				if previous == applications.StatusRunning && inst.Error == "" {
					return nil
				}
				return r.recovered(ctx, &inst, app)
			}
			reinstall = reinstall || !state.Installed
		} else if legacy {
			return nil
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	before := inst
	if err := r.repair(ctx, &inst, app, reinstall); err != nil {
		if upgrade {
			err = r.futrxApps.keepPrevious(ctx, app, &inst, before, err)
		}
		if errors.Is(err, applications.ErrFutrxAppRestored) {
			if saveErr := r.inventory.saveStatus(ctx, &inst, applications.StatusRunning, err.Error()); saveErr != nil {
				return errors.Join(err, saveErr)
			}
			r.events.transition(ctx, inst, previous, applications.StatusRunning)
			return err
		}
		return r.failed(ctx, &inst, err)
	}
	return r.recovered(ctx, &inst, app)
}

// failed keeps evidence that this copy was running before repair. Cancellation
// belongs to the container or server lifetime and leaves the prior state intact.
func (r *restorer) failed(ctx context.Context, inst *applications.Instance, err error) error {
	if ctx.Err() != nil {
		return err
	}
	inst.RecoveryPending = true
	return errors.Join(err, r.inventory.saveStatus(ctx, inst, applications.StatusError, err.Error()))
}

// interruptedCommand matches the old container runner's cancellation message
// before any command output. A matching message alone never authorizes retry.
func interruptedCommand(message string) bool {
	reason, _, _ := strings.Cut(message, "; output:")
	return strings.Contains(reason, "application command (limit ") && strings.HasSuffix(reason, "): context canceled")
}

// repair starts an existing service in place. Only missing or outdated
// installations need their programs and managed files provisioned again.
func (r *restorer) repair(ctx context.Context, inst *applications.Instance, app Application, reinstall bool) error {
	if r.installer == nil {
		return applications.ErrUnavailable
	}
	if !reinstall {
		return r.installer.Start(ctx, InstallSpec{Application: app, Instance: *inst})
	}
	if err := reconcileInstanceEnv(app, inst); err != nil {
		return err
	}
	if err := r.backends.stop(ctx, app, *inst); err != nil {
		return err
	}
	if err := r.futrxApps.assign(ctx, inst, app); err != nil {
		return err
	}
	return r.installer.Install(ctx, InstallSpec{Application: app, Instance: *inst})
}

// recovered keeps the original instance identity, ports, settings and data.
// Background backends are supervised separately. Other backends stay lazy.
func (r *restorer) recovered(ctx context.Context, inst *applications.Instance, app Application) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	previous := inst.Status
	recordProvisioning(inst, app)
	if err := r.inventory.saveStatus(ctx, inst, applications.StatusRunning, ""); err != nil {
		return err
	}
	r.events.transition(ctx, *inst, previous, applications.StatusRunning)
	return nil
}
