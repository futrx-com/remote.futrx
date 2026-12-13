// Package containerstack builds the project-container services and their LXD
// and host-filesystem adapters, which the commands that start Remote, build
// its base image, and upgrade workspaces share. It stays with the commands
// until the container code becomes a feature.
package containerstack

import (
	"time"

	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/assets"
	containerbaseimage "github.com/futrx-com/remote.futrx.com/internal/integration/containers/baseimage"
	containercli "github.com/futrx-com/remote.futrx.com/internal/integration/containers/cli"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
	containercredentials "github.com/futrx-com/remote.futrx.com/internal/integration/containers/credentials"
	containerenvironment "github.com/futrx-com/remote.futrx.com/internal/integration/containers/environment"
	containerinspection "github.com/futrx-com/remote.futrx.com/internal/integration/containers/inspection"
	containerlifecycle "github.com/futrx-com/remote.futrx.com/internal/integration/containers/lifecycle"
	containerlisteners "github.com/futrx-com/remote.futrx.com/internal/integration/containers/listeners"
	containernetwork "github.com/futrx-com/remote.futrx.com/internal/integration/containers/network"
	containerresources "github.com/futrx-com/remote.futrx.com/internal/integration/containers/resources"
	containerruntimeassets "github.com/futrx-com/remote.futrx.com/internal/integration/containers/runtimeassets"
	containerusersetup "github.com/futrx-com/remote.futrx.com/internal/integration/containers/usersetup"
	containerworkspace "github.com/futrx-com/remote.futrx.com/internal/integration/containers/workspace"
	"github.com/futrx-com/remote.futrx.com/internal/integration/hostfs"
	servicecli "github.com/futrx-com/remote.futrx.com/internal/service/container/cli"
	servicecredentials "github.com/futrx-com/remote.futrx.com/internal/service/container/credentials"
	serviceimage "github.com/futrx-com/remote.futrx.com/internal/service/container/image"
	serviceinspection "github.com/futrx-com/remote.futrx.com/internal/service/container/inspection"
	containerlaunch "github.com/futrx-com/remote.futrx.com/internal/service/container/launch"
	servicelifecycle "github.com/futrx-com/remote.futrx.com/internal/service/container/lifecycle"
	serviceprofiles "github.com/futrx-com/remote.futrx.com/internal/service/container/profiles"
)

// hostMappedUID is the host user ID a container's first user maps to.
const hostMappedUID = 1000000

// Stack holds the container services and the adapters they run on.
type Stack struct {
	Lifecycle     *servicelifecycle.Service
	Inspection    *serviceinspection.Service
	Credentials   *servicecredentials.Service
	Environment   *containerenvironment.Client
	CLI           *servicecli.Provisioner
	Listeners     *containerlisteners.Scanner
	Network       *containernetwork.Repairer
	Workspace     *containerworkspace.Provisioner
	RuntimeAssets *containerruntimeassets.Adapter
	Images        *serviceimage.Builder
	UserSetup     *containerusersetup.Provisioner
}

// Options are what a command may set on the stack.
type Options struct {
	// ImageBuildProgress reports a base image build's progress, or is nil.
	ImageBuildProgress serviceimage.ProgressReporter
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
	runner command.Runner,
	configuredProfiles []harnessprovisioning.Profile,
	options Options,
) Stack {
	profiles := serviceprofiles.NewCatalog(configuredProfiles)
	publisher := assets.NewPublisher(runner)
	credentialTransfer := containercredentials.NewAdapter(runner)
	credentials := servicecredentials.NewService(profiles, credentialTransfer)
	environment := containerenvironment.NewClient(runner)
	listeners := containerlisteners.NewScanner(runner)
	network := containernetwork.NewRepairer(runner)
	cliRuntime := containercli.NewClient(runner)
	cli := servicecli.NewProvisioner(cliRuntime, profiles, serviceimage.InstallScript)
	workspace := containerworkspace.NewProvisioner(
		runner,
		profiles,
		publisher,
	)
	runtimeAssets := containerruntimeassets.NewAdapter(runner, publisher)
	images := serviceimage.NewBuilder(
		containerbaseimage.NewClient(runner),
		profiles,
		options.ImageBuildProgress,
	)
	launchProvisioner := containerlaunch.NewProvisioner(
		credentials,
		workspace,
	)
	resources := containerresources.NewManager(runner)
	lifecycle := servicelifecycle.NewService(
		containerlifecycle.NewClient(runner, options.LaunchTimeout),
		serviceimage.Alias,
		hostfs.NewWorkspacePreparer(hostMappedUID, hostMappedUID),
		resources,
		launchProvisioner,
		profiles,
	)
	inspectionAdapter := containerinspection.NewAdapter(runner, profiles)
	inspection := serviceinspection.NewService(serviceinspection.Dependencies{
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
		Workspace:     workspace,
		RuntimeAssets: runtimeAssets,
		Images:        images,
		UserSetup:     containerusersetup.NewProvisioner(runner),
	}
}
