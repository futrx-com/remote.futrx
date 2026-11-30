package applications

import (
	"context"

	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func (s *Service) BrowserContext(ctx context.Context, projectID, email, device string) (string, error) {
	instances, err := s.store.ListProject(ctx, projectID)
	if err != nil {
		return "", err
	}
	for _, instance := range instances {
		if instance.ApplicationID == "browser" && instance.ProjectID == projectID &&
			instance.Scope == ScopeProject && instance.Status == StatusRunning {
			return api.BrowserContextID(instance.Env[api.BrowserAccessTokenKey], email, device), nil
		}
	}
	return "", nil
}
