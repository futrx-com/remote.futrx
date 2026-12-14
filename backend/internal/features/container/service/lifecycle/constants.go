package lifecycle

import "time"

// containerHeadroomBytes is what a new container needs beyond its base image:
// first-boot writes and launch provisioning, plus enough left over that the
// host itself does not run dry, since the default `dir` pool shares the host's
// root filesystem with the backend, DATA_DIR and sshd.
const containerHeadroomBytes uint64 = 2 << 30

const (
	containerWorkspacePath = "/workspace"
	agentHomeDirName       = "agent-home"
)

// mountChangeTimeout bounds migrating, attaching, and restarting for new
// mounts once it has begun. It does not end with the request that started
// it: a container left stopped or half-mounted would not start again.
const mountChangeTimeout = 5 * time.Minute
