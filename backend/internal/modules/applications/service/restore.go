package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// restorer reprovisions running copies and unfinished upgrades after
// a project container is replaced.
type restorer struct {
	inventory *inventory
	installer Installer
	projects  ProjectContainers
	backends  *backendRunner
}

// project reprovisions the running applications of projectID after its root
// filesystem was replaced. Stopped copies stay stopped.
func (r *restorer) project(ctx context.Context, projectID string) error {
	instances, err := r.inventory.store.ListProject(ctx, projectID)
	if err != nil {
		return err
	}
	var failures []error
	for _, snapshot := range instances {
		if snapshot.Status != applications.StatusRunning && snapshot.Status != applications.StatusError {
			continue
		}
		err := r.instance(ctx, snapshot.ID)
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

// instance reprovisions one eligible copy, skipping it when its own
// lifecycle work holds its lock.
func (r *restorer) instance(ctx context.Context, instanceID string) error {
	unlock, acquired := r.inventory.locks.tryLock(instanceID)
	if !acquired {
		return nil
	}
	defer unlock()
	inst, application, err := r.inventory.load(ctx, instanceID)
	if err != nil {
		return err
	}
	// A blocked release stays out of the new container. Its next start after
	// the block is lifted reinstalls it.
	if r.inventory.blocks.check(application) != nil {
		return nil
	}
	// Startup can attempt the upgrade against the old root before the
	// workspace upgrader replaces it. Retry that unfinished version change
	// here and propagate any remaining conflict to the updater. Leave failed
	// first installs and deliberately stopped copies alone.
	retry := inst.Status == applications.StatusError && needsUpgrade(inst, application)
	if retry || (inst.Status == applications.StatusRunning && needsProvisioning(inst, application)) {
		if r.installer == nil {
			err = applications.ErrUnavailable
		} else if err = reconcileInstanceEnv(application, &inst); err == nil {
			err = resolveProjectTarget(ctx, &inst, r.projects)
		}
		if err == nil {
			err = r.backends.stop(ctx, application, inst)
		}
		if err == nil {
			err = r.installer.Install(ctx, InstallSpec{Application: application, Instance: inst})
		}
		if err == nil {
			recordProvisioning(&inst, application)
			err = r.inventory.saveStatus(ctx, &inst, applications.StatusRunning, "")
		}
		if err != nil {
			_ = r.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		}
	}
	return err
}
