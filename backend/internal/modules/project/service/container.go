package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// ChatCleanup removes the conversations owned by a project before the project
// itself is destroyed. Keeping this as a narrow port avoids coupling project
// policy to chat persistence details.
type ChatCleanup interface {
	DeleteProjectChats(ctx context.Context, projectID project.ID) error
}

// ApplicationCleanup removes application instances owned by a project before
// its container is destroyed.
type ApplicationCleanup interface {
	DeleteProjectApplications(ctx context.Context, projectID project.ID) error
}

// ContainerLifecycle is the project service's container state-transition port.
// Implementations may use LXD or any other runtime; project policy only relies
// on these lifecycle operations.
type ContainerLifecycle interface {
	Available() bool
	// Ensure converges a project to one complete, running container with all
	// durable mounts attached.
	Ensure(ctx context.Context, p project.Meta) error
	// CheckCapacity reports ErrInsufficientStorage when the host cannot hold
	// one more project container.
	CheckCapacity(ctx context.Context) error
	Busy(ctx context.Context, containerName string) (bool, error)
	Start(ctx context.Context, containerName string) error
	Stop(ctx context.Context, containerName string) error
	// Restart force-restarts the container from the host, killing any
	// wedged processes inside without needing their cooperation.
	Restart(ctx context.Context, containerName string) error
	Delete(ctx context.Context, containerName string) error
	State(ctx context.Context, containerName string) (ContainerState, error)
	// EnsureResources converges the fleet-default resource envelope (the
	// managed LXD profile) onto an existing container.
	EnsureResources(ctx context.Context, containerName string) error
	// SetResourceLimits applies container-local overrides. Empty values remove
	// overrides so the managed fleet profile becomes effective again.
	SetResourceLimits(ctx context.Context, containerName string, limits project.ContainerLimits) error
}

// ContainerEnvironment applies project secrets to future container sessions.
type ContainerEnvironment interface {
	ApplyDiff(ctx context.Context, containerName string, set map[string]string, unset []string) error
}

// ContainerSetup restores project tooling after mounts and secrets are ready.
// Implementations skip completed setup and retain failures for a later retry.
type ContainerSetup interface {
	Ensure(ctx context.Context, containerName string, environment map[string]string) error
}

// ContainerSetupVerifier reruns the real script after an agent repair, even if
// a success marker exists. Removing or disabling setup is not verification.
type ContainerSetupVerifier interface {
	Verify(ctx context.Context, containerName string, environment map[string]string) error
}

// ContainerInspector returns a best-effort diagnostic snapshot.
type ContainerInspector interface {
	Inspect(ctx context.Context, containerName string) (ContainerInspect, error)
}

// ContainerNetwork repairs guest network configuration.
type ContainerNetwork interface {
	Repair(ctx context.Context, containerName string) error
}

// ContainerProbe tells where a container is on the network and what it reaches.
type ContainerProbe interface {
	Addresses(ctx context.Context, containerName string) ([]string, error)
	// Request has the running container send a GET to url.
	Request(ctx context.Context, containerName, url string) error
}

// ContainerListeners discovers externally reachable guest applications.
type ContainerListeners interface {
	List(ctx context.Context, containerName string) ([]ContainerApp, error)
}

// ContainerDependencies groups the independently replaceable container
// capabilities used by Service. A nil capability preserves the behavior of a
// nil container manager for the operations that consume it.
type ContainerDependencies struct {
	Lifecycle   ContainerLifecycle
	Environment ContainerEnvironment
	Inspector   ContainerInspector
	Network     ContainerNetwork
	Probe       ContainerProbe
	Listeners   ContainerListeners
	Setup       ContainerSetup
}

// ApplicationRecovery receives container transitions under the project lock.
// ProjectReady schedules work and returns immediately. ProjectStopping cancels
// that work and waits for it to leave the container before a destructive change.
type ApplicationRecovery interface {
	ProjectReady(ctx context.Context, projectID string, replaced bool)
	ProjectStopping(projectID string)
}
