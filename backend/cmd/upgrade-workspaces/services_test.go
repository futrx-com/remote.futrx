package main

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
	vaultservice "github.com/futrx-com/remote.futrx.com/internal/modules/vault/service"
)

func TestWorkspaceServicesWorkWhileBackendOwnsConversationStorage(t *testing.T) {
	root := t.TempDir()
	// The backend's own stores hold the conversation database and its lock.
	backend, err := chatservice.OpenDatabase(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = backend.Close() })
	if other, err := chatservice.OpenDatabase(context.Background(), root); err == nil {
		_ = other.Close()
		t.Fatal("fixture did not hold the backend's conversation lock")
	}

	services, err := openWorkspaceServices(root, t.TempDir(), nil, projectservice.ContainerDependencies{})
	if err != nil {
		t.Fatalf("workspace maintenance conflicted with active backend: %v", err)
	}
	ctx := context.Background()
	if _, err := services.Projects.ListVisible(ctx, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := services.Projects.HasAccess(ctx, "abcdef01", "member@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.Applications.ListProject(ctx, "abcdef"); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.List(ctx); err != nil {
		t.Fatalf("workspace maintenance disturbed backend database: %v", err)
	}
}

func TestWorkspaceServicesDoNotCreateConversationStorage(t *testing.T) {
	root := t.TempDir()
	if _, err := openWorkspaceServices(root, t.TempDir(), nil, projectservice.ContainerDependencies{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{chat.DatabaseFile, ".conversations.lock", "transcript-index.sqlite", "chats"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("workspace maintenance touched %s: %v", name, err)
		}
	}
}

// containerVariables keeps the variables a container was given.
type containerVariables map[string]string

func (v containerVariables) ApplyDiff(_ context.Context, _ string, set map[string]string, _ []string) error {
	maps.Copy(v, set)
	return nil
}

func TestAReplacedContainerKeepsItsProtectedSecrets(t *testing.T) {
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	root, workspaces := t.TempDir(), t.TempDir()
	server, err := projectservice.Open(root, workspaces, projectservice.ContainerDependencies{}, projectservice.WithAuthorizer(coreaccess.SystemOnlyAuthorizer{}))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := server.Create(ctx, projectservice.CreateInput{Name: "One"}, "")
	if err != nil {
		t.Fatal(err)
	}
	// The server keeps its key where only its own settings say.
	protected, err := vaultservice.Open(root, filepath.Join(t.TempDir(), "elsewhere.key"), vaultservice.Dependencies{
		Projects: server, Authorizer: coreaccess.SystemOnlyAuthorizer{}, BaseURL: "https://remote.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	for key, outsideRuns := range map[string]bool{"ALWAYS": true, "RUNS": false} {
		if _, err := protected.Save(ctx, meta.ID, key, vaultservice.Input{
			Value: "a-value-nobody-may-read", BaseURL: "https://api.example.com", Auth: vault.Auth{Type: vault.AuthBearer},
			Rules: []string{"GET /**"}, OutsideRuns: outsideRuns,
		}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := protected.UpdateContainers(ctx); err != nil {
		t.Fatal(err)
	}
	want, err := protected.Environment(ctx, meta.ID)
	if err != nil || len(want) != 2 {
		t.Fatalf("environment = %v, %v", want, err)
	}

	container, setup := containerVariables{}, map[string]string{}
	services, err := openWorkspaceServices(root, workspaces, nil, projectservice.ContainerDependencies{
		Lifecycle:   &upgradeTestLifecycle{ensure: func(context.Context, project.Meta) error { return nil }},
		Environment: container,
		Setup: upgradeTestSetup(func(_ context.Context, _ string, environment map[string]string) error {
			setup = environment
			return nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := services.Projects.Upgrade(ctx, meta.ID, false); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(container, want) {
		t.Errorf("the new container has %v, want %v", container, want)
	}
	if setup["ALWAYS_URL"] != want["ALWAYS_URL"] || !strings.HasPrefix(setup["RUNS_URL"], "https://remote.test"+vault.GatewayRoute) || setup["RUNS"] == "" {
		t.Errorf("setup ran with %v", setup)
	}
}
