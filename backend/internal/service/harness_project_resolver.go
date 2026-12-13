package service

import (
	"context"

	servicepermission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// harnessProjectResolver translates the project service's domain model into the
// narrow project view exposed to provider adapters.
type harnessProjectResolver struct {
	projects *projectservice.Service
}

func (r harnessProjectResolver) Get(ctx context.Context, id harnessservice.ProjectID) (harnessservice.Project, error) {
	project, err := r.projects.Get(ctx, project.ID(id))
	return projectForHarness(project), err
}

// Start readies the container for a harness run the caller was already
// admitted to. Runs also start from background contexts that carry no
// authenticated actor, so this is a reviewed trusted internal entry point.
func (r harnessProjectResolver) Start(ctx context.Context, id harnessservice.ProjectID) (harnessservice.Project, error) {
	project, err := r.projects.StartForHarness(servicepermission.ContextWithSystemActor(ctx), project.ID(id))
	return projectForHarness(project), err
}

func (r harnessProjectResolver) ListSecrets(ctx context.Context, id harnessservice.ProjectID) ([]harnessservice.ProjectSecret, error) {
	// Execution already has access to the injected container environment. The
	// UI secrets capability controls inspection/editing, not runtime injection.
	secrets, err := r.projects.ListSecrets(servicepermission.ContextWithSystemActor(ctx), project.ID(id))
	if err != nil {
		return nil, err
	}
	if secrets == nil {
		return nil, nil
	}
	out := make([]harnessservice.ProjectSecret, len(secrets))
	for index, secret := range secrets {
		out[index] = harnessservice.ProjectSecret{Key: secret.Key, Value: secret.Value}
	}
	return out, nil
}

var _ harnessservice.ProjectResolver = harnessProjectResolver{}

func projectForHarness(project project.Meta) harnessservice.Project {
	return harnessservice.Project{
		ID:            harnessservice.ProjectID(project.ID),
		ContainerName: project.ContainerName,
		Status:        harnessservice.ProjectStatus(project.Status),
	}
}
