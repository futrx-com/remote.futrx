// Package launch coordinates best-effort capabilities after a new container
// is launched.
package launch

import "context"

// RegisteredCredentialEnsurer seeds every launch-time credential profile into
// a container.
type RegisteredCredentialEnsurer interface {
	EnsureRegistered(ctx context.Context, containerName string) error
}

// WorkspaceProvisioner creates the workspace skill links inside a container.
type WorkspaceProvisioner interface {
	EnsureSkillLinks(ctx context.Context, containerName string) error
}

// Provisioner applies launch-time capabilities in their stable order. Every
// step is deliberately best-effort so one unavailable capability cannot block
// the remaining migrations or the newly launched container.
type Provisioner struct {
	credentials RegisteredCredentialEnsurer
	workspace   WorkspaceProvisioner
}

// NewProvisioner returns a Provisioner that seeds credentials and then links
// workspace skills.
func NewProvisioner(
	credentials RegisteredCredentialEnsurer,
	workspace WorkspaceProvisioner,
) *Provisioner {
	return &Provisioner{
		credentials: credentials,
		workspace:   workspace,
	}
}

// Provision applies launch-time capabilities in their stable order.
func (p *Provisioner) Provision(ctx context.Context, containerName, _ string) {
	_ = p.credentials.EnsureRegistered(ctx, containerName)
	_ = p.workspace.EnsureSkillLinks(ctx, containerName)
}
