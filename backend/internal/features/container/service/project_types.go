// Package service holds the vocabulary the container feature shares with the
// project and harness features. The integrations reach those features' types
// through these aliases, because an integration imports only its own feature.
package service

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// ContainerState is the runtime's observed container state.
type ContainerState = projectservice.ContainerState

// ContainerLimits is the CPU, memory, and disk envelope set on a container.
type ContainerLimits = project.ContainerLimits

// ContainerInspect is the detailed container report the project page shows.
type ContainerInspect = projectservice.ContainerInspect

// AgentContainerStatus is one agent CLI's install state inside a container.
type AgentContainerStatus = projectservice.AgentContainerStatus

// AuthBundleStatus is one agent's credential sync state inside a container.
type AuthBundleStatus = projectservice.AuthBundleStatus

// AuthBundleFileStatus is one credential file's sync state.
type AuthBundleFileStatus = projectservice.AuthBundleFileStatus

// ContainerApp is a TCP listener a container exposes.
type ContainerApp = projectservice.ContainerApp

// DiskUsage is one filesystem's usage inside a container.
type DiskUsage = projectservice.DiskUsage

// OSInfo is the guest operating system a container runs.
type OSInfo = projectservice.OSInfo

// NetworkInterface is one network interface of a container.
type NetworkInterface = projectservice.NetworkInterface

// ResourceInfo is a container's live CPU, memory, and process usage.
type ResourceInfo = projectservice.ResourceInfo

// WorkspaceInfo is the workspace mount a container reports.
type WorkspaceInfo = projectservice.WorkspaceInfo
