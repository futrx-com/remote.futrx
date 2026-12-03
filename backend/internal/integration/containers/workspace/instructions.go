// Package workspace provisions shared agent instructions and workspace skill
// topology inside project containers.
package workspace

import (
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/assets"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
	serviceprofiles "github.com/futrx-com/remote.futrx.com/internal/service/container/profiles"
)

// Provisioner installs provider-defined and embedded assets — skill
// compatibility links — in the persistent project workspace, and supplies the
// shared agent instructions.
type Provisioner struct {
	runner       command.Runner
	profiles     serviceprofiles.Source
	publisher    *assets.Publisher
	instructions string
}

// NewProvisioner returns a workspace provisioner backed by shared container
// dependencies.
func NewProvisioner(
	runner command.Runner,
	profileSource serviceprofiles.Source,
	publisher *assets.Publisher,
	instructions []byte,
) *Provisioner {
	return &Provisioner{
		runner:       runner,
		profiles:     profileSource,
		publisher:    publisher,
		instructions: string(instructions),
	}
}

// HarnessInstructions returns the rendered shared instructions that providers
// pass to the agent as system instructions.
func (p *Provisioner) HarnessInstructions() string {
	return p.instructions
}
