// Package containerstack wires the container module: its services and their
// LXD and host-filesystem adapters, which the commands that start Remote,
// build its base image, and upgrade workspaces share. It lives with the
// commands because only a composition root may build a module's
// integrations.
package containerstack

import (
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	lxdbaseimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/baseimage"
	lxdcli "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/cli"
	lxdcredentials "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/credentials"
	lxdenvironment "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/environment"
	"github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/hostfs"
	lxdinspection "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/inspection"
	lxdlifecycle "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/lifecycle"
	lxdlisteners "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/listeners"
	lxdnetwork "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/network"
	lxdresources "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/resources"
	lxdruntimeassets "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/runtimeassets"
	lxdusersetup "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/usersetup"
	lxdworkspace "github.com/futrx-com/remote.futrx.com/internal/modules/container/integration/workspace"
	containercli "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/cli"
	containercredentials "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/credentials"
	containerimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	containerinspection "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/inspection"
	containerlaunch "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/launch"
	containerlifecycle "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/lifecycle"
	containerprofiles "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// hostMappedUID is the host user ID a container's first user maps to.
const hostMappedUID = 1000000

// Stack holds the container services and the adapters they run on.
type Stack struct {
	Lifecycle     *containerlifecycle.Service
	Inspection    *containerinspection.Service
	Credentials   *containercredentials.Service
	Environment   *lxdenvironment.Client
	CLI           *containercli.Provisioner
	Listeners     *lxdlisteners.Scanner
	Network       *lxdnetwork.Repairer
	Probe         *lxdnetwork.Probe
	Workspace     *lxdworkspace.Provisioner
	RuntimeAssets *lxdruntimeassets.Adapter
	Images        *containerimage.Builder
	UserSetup     *lxdusersetup.Provisioner
}

// Options are what a command may set on the stack.
type Options struct {
	// ImageBuildProgress reports a base image build's progress, or is nil.
	ImageBuildProgress containerimage.ProgressReporter
	// LaunchTimeout bounds launching a container, or is 0 for no limit.
	LaunchTimeout time.Duration
}

// ProjectDependencies exposes only the capabilities consumed by project
// policy. Each capability can be replaced independently in tests or by a
// different runtime adapter.
func (s Stack) ProjectDependencies() projectservice.ContainerDependencies {
	return projectservice.ContainerDependencies{
		Lifecycle:   s.Lifecycle,
		Environment: s.Environment,
		Inspector:   s.Inspection,
		Network:     s.Network,
		Probe:       s.Probe,
		Listeners:   s.Listeners,
		Setup:       s.UserSetup,
	}
}

// HarnessDependencies exposes only the capabilities used while preparing a
// container for an agent provider.
func (s Stack) HarnessDependencies() harnessprovisioning.ContainerDependencies {
	return harnessprovisioning.ContainerDependencies{
		CLI:           s.CLI,
		Credentials:   s.Credentials,
		Workspace:     s.Workspace,
		RuntimeAssets: s.RuntimeAssets,
		Lifecycle:     s.Lifecycle,
	}
}

// New builds the stack over runner, the lxc command, for the harness CLIs'
// provisioning profiles.
func New(
	runner corelxd.Runner,
	configuredProfiles []harnessprovisioning.Profile,
	options Options,
) Stack {
	profiles := containerprofiles.NewCatalog(configuredProfiles)
	publisher := corelxd.NewPublisher(runner)
	credentialTransfer := lxdcredentials.NewAdapter(runner)
	credentials := containercredentials.New(profiles, credentialTransfer)
	environment := lxdenvironment.NewClient(runner)
	listeners := lxdlisteners.NewScanner(runner)
	network := lxdnetwork.NewRepairer(runner)
	cliRuntime := lxdcli.NewClient(runner)
	cli := containercli.NewProvisioner(cliRuntime, profiles, containerimage.InstallScript)
	workspace := lxdworkspace.NewProvisioner(
		runner,
		profiles,
		publisher,
	)
	runtimeAssets := lxdruntimeassets.NewAdapter(runner, publisher)
	images := containerimage.NewBuilder(
		lxdbaseimage.NewClient(runner),
		profiles,
		options.ImageBuildProgress,
	)
	launchProvisioner := containerlaunch.NewProvisioner(
		credentials,
		workspace,
	)
	resources := lxdresources.NewManager(runner)
	lifecycle := containerlifecycle.New(
		lxdlifecycle.NewClient(runner, options.LaunchTimeout),
		containerimage.Alias,
		hostfs.NewWorkspacePreparer(hostMappedUID, hostMappedUID),
		resources,
		launchProvisioner,
		profiles,
	)
	inspectionAdapter := lxdinspection.NewAdapter(runner, profiles)
	inspection := containerinspection.New(containerinspection.Dependencies{
		States:        lifecycle,
		Configuration: inspectionAdapter,
		Runtime:       inspectionAdapter,
		Guest:         inspectionAdapter,
		Agents:        inspectionAdapter,
		Credentials:   inspectionAdapter,
	})

	return Stack{
		Lifecycle:     lifecycle,
		Inspection:    inspection,
		Credentials:   credentials,
		Environment:   environment,
		CLI:           cli,
		Listeners:     listeners,
		Network:       network,
		Probe:         lxdnetwork.NewProbe(runner),
		Workspace:     workspace,
		RuntimeAssets: runtimeAssets,
		Images:        images,
		UserSetup:     lxdusersetup.NewProvisioner(runner),
	}
}
