package config

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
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

const hostMappedUID = 1000000

// ContainerStack is the composition root for container application services
// and their LXD/host-filesystem adapters.
type ContainerStack struct {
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

// ContainerStackOptions supplies presentation dependencies to the container
// composition root.
type ContainerStackOptions struct {
	ImageBuildProgress serviceimage.ProgressReporter
}

// ProjectDependencies exposes only the capabilities consumed by project
// policy. Each capability can be replaced independently in tests or by a
// different runtime adapter.
func (s ContainerStack) ProjectDependencies() projectservice.ContainerDependencies {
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
func (s ContainerStack) HarnessDependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           s.CLI,
		Credentials:   s.Credentials,
		Workspace:     s.Workspace,
		RuntimeAssets: s.RuntimeAssets,
		Lifecycle:     s.Lifecycle,
	}
}

func NewContainerStack(
	runner command.Runner,
	configuredProfiles []provisioning.Profile,
	options ContainerStackOptions,
) ContainerStack {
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
		containerlifecycle.NewClient(runner, envDuration("FUTRX_LAUNCH_TIMEOUT", 0)),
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

	return ContainerStack{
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
