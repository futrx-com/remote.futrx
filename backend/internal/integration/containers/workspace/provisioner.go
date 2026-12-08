// Package workspace provisions skills and compatibility links inside project containers.
package workspace

import (
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/assets"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
	serviceprofiles "github.com/futrx-com/remote.futrx.com/internal/service/container/profiles"
)

// Provisioner installs embedded skills and provider compatibility links.
type Provisioner struct {
	runner    command.Runner
	profiles  serviceprofiles.Source
	publisher *assets.Publisher
}

// NewProvisioner returns a workspace provisioner backed by shared container
// dependencies.
func NewProvisioner(
	runner command.Runner,
	profileSource serviceprofiles.Source,
	publisher *assets.Publisher,
) *Provisioner {
	return &Provisioner{
		runner:    runner,
		profiles:  profileSource,
		publisher: publisher,
	}
}
