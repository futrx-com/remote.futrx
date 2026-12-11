package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/execution"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestExecutionPreparerAppliesSharedWorkflowInOrder(t *testing.T) {
	recorder := &executionPreparationRecorder{}
	profile := executionPreparationTestProfile()
	preparer := execution.New(
		executionPreparationProjects{recorder: recorder},
		executionPreparationDependencies(recorder),
		execution.Options{
			Provider: "future-agent",
			Profile:  profile,
			BeforeCredentials: func(provisioning.Profile) error {
				recorder.calls = append(recorder.calls, "before-credentials")
				return nil
			},
		},
	)
	profile.CLI.Binary = "mutated-after-construction"

	var events []string
	prepared, err := preparer.Prepare(context.Background(), service.ProjectPreparationRequest{
		ProjectID:      "project-id",
		ConversationID: "conversation-id",
	}, func(event service.Event) {
		events = append(events, string(event.Provider)+":"+event.ConversationID+":"+event.Subtype)
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{
		"get", "start", "cli:future", "before-credentials", "credentials",
		"runtime-assets", "skill-links", "lifecycle", "secrets",
	}
	if !slices.Equal(recorder.calls, wantCalls) {
		t.Fatalf("preparation calls\n got: %v\nwant: %v", recorder.calls, wantCalls)
	}
	if !slices.Equal(events, []string{
		"future-agent:conversation-id:container_starting",
		"future-agent:conversation-id:container_preparing",
	}) {
		t.Fatalf("events = %v", events)
	}
	if prepared.ID != "project-id" || prepared.ContainerName != "project-container" ||
		len(prepared.Secrets) != 1 || prepared.Secrets[0].Key != "PROJECT_SECRET" {
		t.Fatalf("prepared project = %#v", prepared)
	}
	if recorder.runtimeAssetContainer != "project-container" || len(recorder.runtimeAssets) != 1 ||
		recorder.runtimeAssets[0].Path != "/root/.future/runtime.json" ||
		string(recorder.runtimeAssets[0].Content) != "runtime-template" {
		t.Fatalf("runtime asset request = container %q, templates %#v",
			recorder.runtimeAssetContainer, recorder.runtimeAssets)
	}
}

func TestExecutionPreparerPreservesStrictSkillLinkPolicy(t *testing.T) {
	recorder := &executionPreparationRecorder{skillLinkError: errors.New("link failed")}
	preparer := execution.New(
		executionPreparationProjects{recorder: recorder},
		executionPreparationDependencies(recorder),
		execution.Options{
			Provider:           "future-agent",
			Profile:            executionPreparationTestProfile(),
			SkillLinksRequired: true,
		},
	)
	_, err := preparer.Prepare(
		context.Background(),
		service.ProjectPreparationRequest{ProjectID: "project-id"},
		nil,
	)
	if err == nil || err.Error() != "prepare workspace skill links: link failed" {
		t.Fatalf("Prepare error = %v", err)
	}
}

func TestExecutionPreparerUsesRunCredentialOverride(t *testing.T) {
	recorder := &executionPreparationRecorder{}
	preparer := execution.New(
		executionPreparationProjects{recorder: recorder},
		executionPreparationDependencies(recorder),
		execution.Options{Provider: "future-agent", Profile: executionPreparationTestProfile()},
	)
	override := provisioning.CredentialSpec{
		Name: "isolated-account", HostDir: "/host/run", ContainerDir: "/root/.future/run",
		Files: []provisioning.CredentialFile{{HostPath: "/host/run/auth.json", ContainerPath: "/root/.future/run/auth.json"}},
	}
	_, err := preparer.Prepare(context.Background(), service.ProjectPreparationRequest{
		ProjectID: "project-id", Credentials: &override,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if recorder.credentials.Name != "isolated-account" || recorder.credentials.ContainerDir != "/root/.future/run" {
		t.Fatalf("prepared credentials = %#v", recorder.credentials)
	}
}

func TestExecutionPreparerRuntimeAssetFailurePreservesErrorAndShortCircuits(t *testing.T) {
	recorder := &executionPreparationRecorder{runtimeAssetError: errors.New("publish failed")}
	preparer := execution.New(
		executionPreparationProjects{recorder: recorder},
		executionPreparationDependencies(recorder),
		execution.Options{Provider: "future-agent", Profile: executionPreparationTestProfile()},
	)

	_, err := preparer.Prepare(
		context.Background(),
		service.ProjectPreparationRequest{ProjectID: "project-id"},
		nil,
	)
	if err == nil || err.Error() != "push agent runtime assets to container: publish failed" {
		t.Fatalf("Prepare error = %v", err)
	}
	wantCalls := []string{
		"get", "start", "cli:future", "credentials", "runtime-assets",
	}
	if !slices.Equal(recorder.calls, wantCalls) {
		t.Fatalf("preparation calls\n got: %v\nwant: %v", recorder.calls, wantCalls)
	}
}

type executionPreparationRecorder struct {
	calls                 []string
	skillLinkError        error
	runtimeAssetError     error
	runtimeAssetContainer string
	runtimeAssets         []provisioning.RuntimeAsset
	credentials           provisioning.CredentialSpec
}

type executionPreparationProjects struct{ recorder *executionPreparationRecorder }

func (p executionPreparationProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	p.recorder.calls = append(p.recorder.calls, "get")
	return service.Project{ID: "project-id", ContainerName: "project-container", Status: "stopped"}, nil
}

func (p executionPreparationProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	p.recorder.calls = append(p.recorder.calls, "start")
	return service.Project{}, nil
}

func (p executionPreparationProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	p.recorder.calls = append(p.recorder.calls, "secrets")
	return []service.ProjectSecret{{Key: "PROJECT_SECRET", Value: "value"}}, nil
}

type executionPreparationCLI struct{ recorder *executionPreparationRecorder }

func (p executionPreparationCLI) Ensure(_ context.Context, _ string, spec provisioning.CLISpec) error {
	p.recorder.calls = append(p.recorder.calls, "cli:"+spec.Binary)
	return nil
}

type executionPreparationCredentials struct{ recorder *executionPreparationRecorder }

func (p executionPreparationCredentials) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	p.recorder.calls = append(p.recorder.calls, "credentials")
	p.recorder.credentials = spec
	return nil
}

func (p executionPreparationCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

type executionPreparationWorkspace struct{ recorder *executionPreparationRecorder }

func (p executionPreparationWorkspace) EnsureSkillLinks(context.Context, string) error {
	p.recorder.calls = append(p.recorder.calls, "skill-links")
	return p.recorder.skillLinkError
}

type executionPreparationRuntimeAssets struct{ recorder *executionPreparationRecorder }

func (p executionPreparationRuntimeAssets) Ensure(
	_ context.Context,
	containerName string,
	assets []provisioning.RuntimeAsset,
) error {
	p.recorder.calls = append(p.recorder.calls, "runtime-assets")
	p.recorder.runtimeAssetContainer = containerName
	p.recorder.runtimeAssets = assets
	return p.recorder.runtimeAssetError
}

type executionPreparationLifecycle struct{ recorder *executionPreparationRecorder }

func (p executionPreparationLifecycle) EnsureBootAutostart(context.Context, string) error {
	p.recorder.calls = append(p.recorder.calls, "lifecycle")
	return nil
}

func executionPreparationDependencies(recorder *executionPreparationRecorder) provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           executionPreparationCLI{recorder},
		Credentials:   executionPreparationCredentials{recorder},
		Workspace:     executionPreparationWorkspace{recorder},
		RuntimeAssets: executionPreparationRuntimeAssets{recorder},
		Lifecycle:     executionPreparationLifecycle{recorder},
	}
}

func executionPreparationTestProfile() provisioning.Profile {
	return provisioning.Profile{
		ID:  "future-agent",
		CLI: provisioning.CLISpec{Binary: "future"},
		Credentials: provisioning.CredentialSpec{Files: []provisioning.CredentialFile{{
			HostPath: "/host/credentials", ContainerPath: "/root/.future/credentials",
		}}},
		RuntimeAssets: []provisioning.RuntimeAsset{{
			Content:  []byte("runtime-template"),
			Path:     "/root/.future/runtime.json",
			HashPath: "/root/.future/.runtime.sha256",
		}},
	}
}
