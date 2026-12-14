package containerinstall

import (
	"context"
	"fmt"
	"path"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// skillPublisher puts an application's skills where the project's agent
// reads them, and takes them back.
type skillPublisher struct {
	cli       containerCLI
	catalog   Catalog
	publisher *corelxd.Publisher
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
func (p skillPublisher) remove(ctx context.Context, spec service.InstallSpec) error {
	for _, name := range spec.Application.Skills {
		dir := path.Join(applications.ContainerSkillsRoot, name)
		// Never recursively delete a project directory or a user-edited skill.
		_, err := p.cli.exec(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, "bash", "-ec", `
    [[ -d "$1" && ! -L "$1" && -f "$3" && ! -L "$3" ]] || exit 0
    if [[ -f "$2" && ! -L "$2" ]]; then
      hash=$(sha256sum < "$2")
      if [[ "${hash%% *}" == "$(cat -- "$3")" ]]; then rm -f -- "$2"; fi
    fi
    rm -f -- "$3"
    rmdir --ignore-fail-on-non-empty -- "$1"
  `, "remove-skill", dir, path.Join(dir, applications.SkillFile), path.Join(dir, applications.SkillHashFile))
		if err != nil {
			return fmt.Errorf("remove skill %s: %w", name, err)
		}
	}
	return nil
}
