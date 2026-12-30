package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// ProjectCleanup removes application instances owned by a project.
type ProjectCleanup struct {
	service *Service
}

// NewProjectCleanup creates project cleanup over the applications service.
func NewProjectCleanup(service *Service) ProjectCleanup {
	return ProjectCleanup{service: service}
}

// DeleteProjectApplications stops project backends and removes their instance
// records before the owning project container is destroyed.
func (cleanup ProjectCleanup) DeleteProjectApplications(ctx context.Context, projectID project.ID) error {
	s := cleanup.service
	instances, err := s.inventory.store.ListProject(ctx, string(projectID))
	if err != nil {
		return fmt.Errorf("list project applications: %w", err)
	}

	var failures []error
	for _, snapshot := range instances {
		unlock := s.inventory.locks.lock(snapshot.ID)
		inst, found, getErr := s.inventory.store.Get(ctx, snapshot.ID)
		if getErr != nil {
			unlock()
			failures = append(failures, fmt.Errorf("load application %s: %w", snapshot.ID, getErr))
			continue
		}
		if !found || inst.ProjectID != string(projectID) {
			unlock()
			continue
		}
		if application, ok := s.inventory.registry.Get(inst.ApplicationID); ok {
			if err := s.backends.stop(ctx, application, inst); err != nil {
				failures = append(failures, fmt.Errorf("stop application %s: %w", inst.ID, err))
			}
		}
		if err := s.inventory.store.Delete(ctx, inst.ID); err != nil {
			failures = append(failures, fmt.Errorf("delete application %s: %w", inst.ID, err))
		}
		unlock()
	}
	return errors.Join(failures...)
}
