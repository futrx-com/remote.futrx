package resources

import "time"

const (
	// ProfileName is the backend-managed LXD profile attached to every
	// project container alongside `default`. LXD precedence: container-local
	// config wins over profile config, so a per-project
	// `lxc config set <container> limits.memory 8GiB` overrides the fleet
	// default without touching the profile.
	ProfileName = "futrx-workspace"

	queryTimeout = 10 * time.Second

	// nicDevice is the network device the managed profile defines. It has the
	// name of the `default` profile's device, so it replaces that device.
	nicDevice = "eth0"
)
