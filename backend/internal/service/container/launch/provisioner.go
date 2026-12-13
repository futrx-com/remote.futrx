// Package launch coordinates best-effort capabilities after a new container
// is launched.
package launch

import "context"

type RegisteredCredentialEnsurer interface {
	EnsureRegistered(ctx context.Context, containerName string) error
}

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
