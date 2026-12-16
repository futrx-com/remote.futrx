package containerinstall

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"path"
	"runtime"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

//go:embed managed_files.sh
var managedFiles string

// managedPublisher reconciles the instance's actual receipts with the
// requested release. The previous package may already be gone from the host.
type managedPublisher struct {
	cli     containerCLI
	catalog Catalog
}

// run passes names as arguments and skill bytes on stdin, never as shell source.
func (p managedPublisher) run(ctx context.Context, spec service.InstallSpec, input io.Reader, mode, kind, root string, names ...string) error {
	base := path.Join(applications.ContainerBuildMarkerDir, spec.Application.ID)
	// The workspace survives project container replacement. Keep skill
	// receipts there too so a restore can verify the existing files.
	if kind == "skills" {
		base = path.Join(path.Dir(root), ".remote-"+spec.Application.ID)
	}
	args := []string{"bash", "-c", managedFiles, "managed-files", mode, base, kind, root}
	out, err := p.cli.execStdin(ctx, spec.Instance.ContainerName, nil, applications.ContainerControlTimeout, input, append(args, names...)...)
	if err != nil {
		return fmt.Errorf("%s %s for %s: %w; output: %s", mode, kind, spec.Application.ID, err, tail(out))
	}
	return nil
}

// reconcile checks both inventories before the first hook and retires
// obsolete files after successful provisioning, including the last file.
func (p managedPublisher) reconcile(ctx context.Context, spec service.InstallSpec, mode string) error {
	app, inst := spec.Application, spec.Instance
	removeAll := mode == "uninstall" || mode == "retry"
	if app.Container != nil || inst.ContainerBuildVersion != "" {
		var names []string
		if !removeAll && app.Container != nil {
			names = app.Container.Commands
			// A single root program in a development catalog uses the app ID.
			if len(names) == 0 {
				names = []string{app.ID}
			}
		}
		if err := p.run(ctx, spec, nil, mode, "commands", "/usr/local/bin", names...); err != nil {
			return err
		}
	}
	if inst.Scope == applications.ScopeProject && (len(app.Skills) > 0 || inst.ManagedSkills) {
		names := app.Skills
		if removeAll {
			names = nil
		}
		return p.run(ctx, spec, nil, mode, "skills", applications.ContainerSkillsRoot, names...)
	}
	return nil
}

// publish updates each project skill only after checking its ownership.
func (p managedPublisher) publish(ctx context.Context, spec service.InstallSpec) error {
	if spec.Instance.Scope == applications.ScopeGlobal {
		return nil
	}
	for _, name := range spec.Application.Skills {
		body, ok := p.catalog.Skill(spec.Application.ID, name)
		if !ok {
			return fmt.Errorf("skill %q is declared by application %q but cannot be read", name, spec.Application.ID)
		}
		if err := p.run(ctx, spec, bytes.NewReader(body), "publish", "skills", applications.ContainerSkillsRoot, name, corelxd.Hash(body)); err != nil {
			return fmt.Errorf("skill %q: %w", name, err)
		}
	}
	return nil
}

// adoptLegacy runs on the first provisioning of a source-era instance. This
// must happen in the target container, which may have been stopped or skipped
// when the offline host migration replaced the packages.
func (p managedPublisher) adoptLegacy(ctx context.Context, spec service.InstallSpec) error {
	inst := spec.Instance
	if inst.ApplicationVersion == spec.Application.Version || inst.ApplicationID != spec.Application.ID {
		return nil
	}
	for _, f := range legacyFiles(inst.ApplicationID, inst.ApplicationVersion) {
		if f.build == "" {
			if inst.Scope == applications.ScopeProject && !inst.ManagedSkills {
				if err := p.run(ctx, spec, nil, "adopt", "skills", applications.ContainerSkillsRoot, f.name, f.sha256, ""); err != nil {
					return err
				}
			}
			continue
		}
		if f.build != inst.ContainerBuildVersion {
			continue
		}
		digest := f.sha256
		if runtime.GOARCH == "arm64" {
			digest = f.arm64
		}
		if err := p.run(ctx, spec, nil, "adopt", "commands", "/usr/local/bin", f.name, digest, f.build); err != nil {
			return err
		}
	}
	return nil
}
