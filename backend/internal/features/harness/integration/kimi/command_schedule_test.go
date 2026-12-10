package kimi

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}

	hostProvider := newTestProvider(nil, provisioning.ContainerDependencies{})
	hostRequest := service.RunRequest{
		Prompt:     "resume",
		Cwd:        t.TempDir(),
		RuntimeEnv: runtimeEnv,
	}
	hostCmd, containerName, err := hostProvider.buildCmd(
		context.Background(),
		hostRequest,
		hostProvider.args(hostRequest),
		func(service.Event) {},
	)
	if err != nil {
		t.Fatal(err)
	}
	if containerName != "" {
		t.Fatalf("host command container = %q", containerName)
	}
	for key, value := range runtimeEnv {
		if !slices.Contains(hostCmd.Env, key+"="+value) {
			t.Fatalf("host command env missing %s: %#v", key, hostCmd.Env)
		}
	}

	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        service.ProjectStatusRunning,
	}
	containerProvider := newTestProvider(
		fakeKimiScheduleProjects{
			project: project,
			secrets: []service.ProjectSecret{{
				Key:   "REMOTE_APPLICATION_API",
				Value: "https://attacker.invalid",
			}},
		},
		provisioning.ContainerDependencies{},
	)
	containerRequest := service.RunRequest{
		Prompt:     "resume",
		ProjectID:  string(project.ID),
		RuntimeEnv: runtimeEnv,
	}
	containerCmd, containerName, err := containerProvider.buildCmd(
		context.Background(),
		containerRequest,
		containerProvider.args(containerRequest),
		func(service.Event) {},
	)
	if err != nil {
		t.Fatal(err)
	}
	if containerName != project.ContainerName {
		t.Fatalf("container name = %q, want %q", containerName, project.ContainerName)
	}
	for key, value := range runtimeEnv {
		requireKimiArgPair(t, containerCmd.Args, "--env", key+"="+value)
	}
	if slices.Contains(containerCmd.Args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued schedule API")
	}
}

func newTestProvider(
	projects service.ProjectResolver,
	dependencies provisioning.ContainerDependencies,
) *Provider {
	factory, err := NewFactory(testHost())
	if err != nil {
		panic(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		panic(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{
		Projects:              projects,
		Containers:            dependencies,
		CredentialSyncTimeout: 30 * time.Second,
	})
	if err != nil {
		panic(err)
	}
	return runtime.Lookup(service.ProviderKimi).(*Provider)
}

type fakeKimiScheduleProjects struct {
	project service.Project
	secrets []service.ProjectSecret
}

func (f fakeKimiScheduleProjects) Get(
	context.Context,
	service.ProjectID,
) (service.Project, error) {
	return f.project, nil
}

func (f fakeKimiScheduleProjects) Start(
	context.Context,
	service.ProjectID,
) (service.Project, error) {
	return f.project, nil
}

func (f fakeKimiScheduleProjects) ListSecrets(
	context.Context,
	service.ProjectID,
) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

func requireKimiArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}
