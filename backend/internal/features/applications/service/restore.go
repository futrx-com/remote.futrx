package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// restorer reprovisions the running copies of a project whose container was
// replaced.
type restorer struct {
	inventory *inventory
	installer Installer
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
		if snapshot.Status != applications.StatusRunning {
			continue
		}
		err := r.instance(ctx, snapshot.ID)
		if err != nil {
			failures = append(failures, fmt.Errorf("restore application %s: %w", snapshot.ApplicationID, err))
		}
	}
	return errors.Join(failures...)
}

// instance reprovisions one running copy, skipping it when its own
// lifecycle work holds its lock.
func (r *restorer) instance(ctx context.Context, instanceID string) error {
	unlock, acquired := r.inventory.locks.tryLock(instanceID)
	if !acquired {
		return nil
	}
	defer unlock()
	inst, application, err := r.inventory.load(ctx, instanceID)
	if err == nil && inst.Status == applications.StatusRunning && application.NeedsContainer() {
		if r.installer == nil {
			err = applications.ErrUnavailable
		} else if err = reconcileInstanceEnv(application, &inst); err == nil {
			err = r.backends.stop(ctx, application, inst)
		}
		if err == nil {
			err = r.installer.Install(ctx, InstallSpec{Application: application, Instance: inst})
		}
		if err == nil {
			inst.ApplicationVersion = application.Version
			inst.ContainerBuildVersion = application.containerBuildVersion()
			err = r.inventory.saveStatus(ctx, &inst, applications.StatusRunning, "")
		}
		if err != nil {
			_ = r.inventory.saveStatus(ctx, &inst, applications.StatusError, err.Error())
		}
	}
	return err
}
