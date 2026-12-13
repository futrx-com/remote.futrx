// Package execution owns provider-neutral project preparation for harness runs.
// Provider adapters declare the small policy differences and retain their own
// host commands, CLI arguments, stdin strategy, and output protocol.
package execution

import (
	"context"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Options is the per-provider policy a Preparer applies: which provider it
// serves, the provisioning profile to install, and error-wording and
// skill-link overrides.
type Options struct {
	// Provider identifies system events and supplies default error wording.
	Provider service.ProviderID
	// Profile is the exact provisioning policy already validated by the module
	// factory. New clones it before retaining any slices or template bytes.
	Profile provisioning.Profile
	// CLIErrorOperation and CredentialErrorOperation override the provider-based
	// default prefixes when compatibility requires established user-facing text.
	CLIErrorOperation        string
	CredentialErrorOperation string
	// BeforeCredentials receives an isolated profile snapshot for provider-specific
	// validation immediately before the generic credential synchronizer is invoked.
	BeforeCredentials func(provisioning.Profile) error
	// SkillLinksRequired turns the otherwise best-effort compatibility-link
	// migration into a fatal run prerequisite.
	SkillLinksRequired bool
}

// Preparer gets a project's container running and provisioned (CLI,
// credentials, runtime assets, skill links, boot autostart) before a harness
// run. It is the service.ProjectPreparer that New returns.
type Preparer struct {
	projects   service.ProjectResolver
	containers provisioning.ContainerDependencies
	options    Options
}

// New returns nil when no project resolver is available, allowing host-only
// runtime composition and focused tests without a project service.
func New(
	projects service.ProjectResolver,
	containers provisioning.ContainerDependencies,
	options Options,
) service.ProjectPreparer {
	if projects == nil {
		return nil
	}
	options.Profile = options.Profile.Clone()
	return &Preparer{projects: projects, containers: containers, options: options}
}

// Prepare looks up the request's project, starts its container, provisions it
// when container dependencies are wired, and returns the project's ID,
// container name, and secrets. It emits container_starting and
// container_preparing system events through emit (which may be nil) and blocks
// until each step is done. Failing to list secrets is not an error; the result
// then has no secrets.
func (p *Preparer) Prepare(
	ctx context.Context,
	request service.ProjectPreparationRequest,
	emit func(service.Event),
) (service.PreparedProject, error) {
	project, err := p.projects.Get(ctx, request.ProjectID)
	if err != nil {
		return service.PreparedProject{}, fmt.Errorf("project not found (%s): %w", request.ProjectID, err)
	}
	if project.ContainerName == "" {
		return service.PreparedProject{}, fmt.Errorf("project %s has no container - recreate the project", project.ID)
	}
	if project.Status != service.ProjectStatusRunning {
		p.emitSystem(request, emit, "container_starting")
	}
	if _, err := p.projects.Start(ctx, project.ID); err != nil {
		return service.PreparedProject{}, fmt.Errorf("start container: %w", err)
	}
	if err := p.containers.Validate(); err != nil {
		return service.PreparedProject{}, err
	}
	if !p.containers.IsZero() {
		p.emitSystem(request, emit, "container_preparing")
		if err := p.prepareContainer(ctx, request, project.ContainerName); err != nil {
			return service.PreparedProject{}, err
		}
	}

	prepared := service.PreparedProject{ID: project.ID, ContainerName: project.ContainerName}
	if secrets, err := p.projects.ListSecrets(ctx, project.ID); err == nil {
		prepared.Secrets = secrets
	}
	return prepared, nil
}

// prepareContainer installs the provider CLI, seeds credentials (the request's
// override, if any, else the profile's), pushes runtime assets plus the
// request's instruction asset, links workspace skills, and turns on boot
// autostart in the named container. It stops at the first failure; a
// skill-link failure counts only when Options.SkillLinksRequired is set.
func (p *Preparer) prepareContainer(
	ctx context.Context,
	request service.ProjectPreparationRequest,
	containerName string,
) error {
	if err := p.containers.CLI.Ensure(ctx, containerName, p.options.Profile.CLI); err != nil {
		return fmt.Errorf("%s: %w", p.cliErrorOperation(), err)
	}
	profile := p.options.Profile.Clone()
	if request.Credentials != nil {
		profile.Credentials = request.Credentials.Clone()
	}
	if !profile.Credentials.Empty() {
		if p.options.BeforeCredentials != nil {
			if err := p.options.BeforeCredentials(profile.Clone()); err != nil {
				return fmt.Errorf("%s: %w", p.credentialErrorOperation(), err)
			}
		}
		if err := p.containers.Credentials.Ensure(ctx, containerName, profile.Credentials); err != nil {
			return fmt.Errorf("%s: %w", p.credentialErrorOperation(), err)
		}
	}
	if request.InstructionAsset != nil {
		profile.RuntimeAssets = append(profile.RuntimeAssets, *request.InstructionAsset)
	}
	if err := p.containers.RuntimeAssets.Ensure(ctx, containerName, profile.RuntimeAssets); err != nil {
		return fmt.Errorf("push agent runtime assets to container: %w", err)
	}
	if err := p.containers.Workspace.EnsureSkillLinks(ctx, containerName); err != nil && p.options.SkillLinksRequired {
		return fmt.Errorf("prepare workspace skill links: %w", err)
	}
	if err := p.containers.Lifecycle.EnsureBootAutostart(ctx, containerName); err != nil {
		return fmt.Errorf("set container boot.autostart: %w", err)
	}
	return nil
}

// cliErrorOperation returns the prefix for CLI install errors: the
// configured override, or "install <provider> in container".
func (p *Preparer) cliErrorOperation() string {
	if p.options.CLIErrorOperation != "" {
		return p.options.CLIErrorOperation
	}
	return "install " + string(p.options.Provider) + " in container"
}

// credentialErrorOperation returns the prefix for credential seeding errors:
// the configured override, or "seed <provider> auth in container".
func (p *Preparer) credentialErrorOperation() string {
	if p.options.CredentialErrorOperation != "" {
		return p.options.CredentialErrorOperation
	}
	return "seed " + string(p.options.Provider) + " auth in container"
}

// emitSystem sends a system event with the given subtype for the request's
// conversation, stamped with the current time. It does nothing if emit is nil.
func (p *Preparer) emitSystem(
	request service.ProjectPreparationRequest,
	emit func(service.Event),
	subtype string,
) {
	if emit == nil {
		return
	}
	emit(service.Event{
		T:              time.Now().UnixMilli(),
		Type:           service.EventSystem,
		Provider:       p.options.Provider,
		ConversationID: request.ConversationID,
		Subtype:        subtype,
	})
}
