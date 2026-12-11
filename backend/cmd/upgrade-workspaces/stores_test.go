package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

func TestWorkspaceStoresWorkWhileBackendOwnsConversationStorage(t *testing.T) {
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

	stores, err := newWorkspaceStores(root, t.TempDir(), projectservice.ContainerDependencies{})
	if err != nil {
		t.Fatalf("workspace maintenance conflicted with active backend: %v", err)
	}
	ctx := context.Background()
	if _, err := stores.Projects.ListVisible(ctx, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := stores.Projects.HasAccess(ctx, "abcdef01", "member@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := stores.Applications.ListProject(ctx, "abcdef"); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.List(ctx); err != nil {
		t.Fatalf("workspace maintenance disturbed backend database: %v", err)
	}
}

func TestWorkspaceStoresDoNotCreateConversationStorage(t *testing.T) {
	root := t.TempDir()
	if _, err := newWorkspaceStores(root, t.TempDir(), projectservice.ContainerDependencies{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{chat.DatabaseFile, ".conversations.lock", "transcript-index.sqlite", "chats"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Errorf("workspace maintenance touched %s: %v", name, err)
		}
	}
}
