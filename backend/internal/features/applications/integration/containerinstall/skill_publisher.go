package containerinstall

import (
	"context"
	"fmt"
	"path"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/assets"
)

// skillPublisher puts an application's skills where the project's agent
// reads them, and takes them back.
type skillPublisher struct {
	cli       containerCLI
	catalog   Catalog
	publisher *assets.Publisher
}

// publish puts an application's skills where the project's agent reads them.
// A global app has no project workspace, so it publishes nothing.
func (p skillPublisher) publish(ctx context.Context, spec service.InstallSpec) error {
	if spec.Instance.Scope == applications.ScopeGlobal {
		return nil
	}
	for _, name := range spec.Application.Skills {
		body, ok := p.catalog.Skill(spec.Application.ID, name)
		if !ok {
			return fmt.Errorf("skill %q is declared by application %q but cannot be read", name, spec.Application.ID)
		}
		dir := path.Join(applications.ContainerSkillsRoot, name)
		if out, err := p.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "install", "-d", "-m", "755", dir); err != nil {
			return fmt.Errorf("skill %q: create %s: %w; output: %s", name, dir, err, tail(out))
		}
		if err := p.publisher.Push(ctx, spec.Instance.ContainerName, body, path.Join(dir, applications.SkillHashFile), "644", path.Join(dir, applications.SkillFile)); err != nil {
			return fmt.Errorf("skill %q: %w", name, err)
		}
	}
	return nil
}

// remove takes back what publish wrote. An uninstall that leaves the skill
// behind would keep telling the agent about a feature that is gone.
func (p skillPublisher) remove(ctx context.Context, spec service.InstallSpec) {
	if spec.Instance.Scope == applications.ScopeGlobal {
		return
	}
	for _, name := range spec.Application.Skills {
		_, _ = p.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "rm", "-rf", path.Join(applications.ContainerSkillsRoot, name))
	}
}
