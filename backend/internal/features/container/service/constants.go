package service

import "github.com/futrx-com/remote.futrx.com/internal/features/project"

// The container states the runtime reports, as the project feature names them.
const (
	// ContainerStateRunning is a started container.
	ContainerStateRunning = project.ContainerStateRunning
	// ContainerStateStopped is a container that exists but is not running.
	ContainerStateStopped = project.ContainerStateStopped
	// ContainerStateFrozen is a paused container.
	ContainerStateFrozen = project.ContainerStateFrozen
	// ContainerStateMissing is a project whose container does not exist.
	ContainerStateMissing = project.ContainerStateMissing
	// ContainerStateUnknown is a state the runtime could not report.
	ContainerStateUnknown = project.ContainerStateUnknown
)
