package tests

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

func TestKimiBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}

	hostCLI := kimiInstallRecordingCLI(t)
	hostProvider := kimiNewProvider(t, kimiScheduleDependencies(nil))
	hostRequest := service.RunRequest{
		Prompt:     "resume",
		Cwd:        t.TempDir(),
		RuntimeEnv: runtimeEnv,
	}
	if err := hostProvider.Run(context.Background(), hostRequest, nil); err != nil {
		t.Fatal(err)
	}
	if _, inContainer := hostCLI.args(t, "lxc"); inContainer {
		t.Fatal("host run went through a container")
	}
	if _, ran := hostCLI.args(t, "kimi"); !ran {
		t.Fatal("host run did not start kimi")
	}
	hostEnv := hostCLI.env(t, "kimi")
	if !slices.Contains(hostEnv, "KIMI_CODE_NO_AUTO_UPDATE=1") {
		t.Fatal("host Kimi can self-update")
	}
	for key, value := range runtimeEnv {
		if !slices.Contains(hostEnv, key+"="+value) {
			t.Fatalf("host command env missing %s: %#v", key, hostEnv)
		}
	}

	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        service.ProjectStatusRunning,
	}
	containerCLI := kimiInstallRecordingCLI(t)
	containerProvider := kimiNewProvider(t, kimiScheduleDependencies(kimiFakeProjects{
		project: project,
		secrets: []service.ProjectSecret{{
			Key:   "REMOTE_APPLICATION_API",
			Value: "https://attacker.invalid",
		}},
	}))
	containerRequest := service.RunRequest{
		Prompt:     "resume",
		ProjectID:  string(project.ID),
		RuntimeEnv: runtimeEnv,
	}
	if err := containerProvider.Run(context.Background(), containerRequest, nil); err != nil {
		t.Fatal(err)
	}
	containerArgs, ran := containerCLI.args(t, "lxc")
	if !ran {
		t.Fatal("project run did not go through its container")
	}
	// lxc exec runs the CLI in the container named just before "--".
	separator := slices.Index(containerArgs, "--")
	if separator < 1 || containerArgs[separator-1] != project.ContainerName {
		t.Fatalf("container args = %#v, want container %q", containerArgs, project.ContainerName)
	}
	for key, value := range runtimeEnv {
		kimiRequireArgPair(t, containerArgs, "--env", key+"="+value)
	}
	kimiRequireArgPair(t, containerArgs, "--env", "KIMI_CODE_NO_AUTO_UPDATE=1")
	// Kimi runs in its global region (kimi.ai) in the container too, which
	// has no config.toml to say so.
	kimiRequireArgPair(t, containerArgs, "--env", "KIMI_CODE_OAUTH_HOST=https://auth.kimi.ai")
	kimiRequireArgPair(t, containerArgs, "--env", "KIMI_CODE_BASE_URL=https://api.kimi.ai/coding/v1")
	if slices.Contains(containerArgs, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued schedule API")
	}
}

// kimiScheduleDependencies are a Kimi build's dependencies with projects
// resolved by projects (none when nil) and no container provisioning.
func kimiScheduleDependencies(projects service.ProjectResolver) module.BuildDependencies {
	return module.BuildDependencies{
		Projects:              projects,
		Containers:            provisioning.ContainerDependencies{},
		AccountAuthorizer:     &kimiRunAccountAuthorizer{allowChecks: 2},
		CredentialSyncTimeout: 30 * time.Second,
	}
}
