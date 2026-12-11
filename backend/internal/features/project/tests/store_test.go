package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/storage"
)

func TestStoreCreatesUniqueSlugsAndLooksUpBySlug(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	first, err := store.Create(context.Background(), service.Meta{
		Name:   "My Project",
		Slug:   service.Slugify("My Project"),
		Status: project.StatusProvisioning,
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(context.Background(), service.Meta{
		Name:   "My-Project",
		Slug:   service.Slugify("My-Project"),
		Status: project.StatusProvisioning,
	})
	if err != nil {
		t.Fatal(err)
	}

	if first.Slug != "my-project" {
		t.Fatalf("first slug = %q", first.Slug)
	}
	if second.Slug != "my-project-2" {
		t.Fatalf("second slug = %q", second.Slug)
	}
	if first.Cwd == "" || second.Cwd == "" || first.Cwd == second.Cwd {
		t.Fatalf("unexpected cwd values: first=%q second=%q", first.Cwd, second.Cwd)
	}

	got, err := store.GetBySlug(context.Background(), first.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != first.ID {
		t.Fatalf("lookup id = %q, want %q", got.ID, first.ID)
	}

	if err := store.Delete(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.GetBySlug(context.Background(), first.Slug); err == nil {
		t.Fatal("expected deleted slug lookup to fail")
	}
}

func TestStoreRejectsDuplicateProjectNames(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	first, err := store.Create(context.Background(), service.Meta{Name: "My Project"})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"My Project", "  mY pRoJeCt  "} {
		t.Run(name, func(t *testing.T) {
			_, err := store.Create(context.Background(), service.Meta{Name: name})
			if !errors.Is(err, project.ErrNameAlreadyExists) {
				t.Fatalf("Create(%q) error = %v, want %v", name, err, project.ErrNameAlreadyExists)
			}
		})
	}

	projects, err := store.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 || projects[0].ID != first.ID {
		t.Fatalf("projects = %#v, want only %q", projects, first.ID)
	}
}

func TestStoreRejectsRenamingProjectToDuplicateName(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := store.Create(context.Background(), service.Meta{Name: "First Project"}); err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(context.Background(), service.Meta{Name: "Second Project"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = store.Update(context.Background(), second.ID, func(project *service.Meta) {
		project.Name = " first PROJECT "
	})
	if !errors.Is(err, project.ErrNameAlreadyExists) {
		t.Fatalf("Update() error = %v, want %v", err, project.ErrNameAlreadyExists)
	}

	unchanged, err := store.Get(context.Background(), second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchanged.Name != "Second Project" {
		t.Fatalf("name = %q, want %q", unchanged.Name, "Second Project")
	}
}

func TestStoreRejectsConcurrentDuplicateProjectNames(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	const attempts = 8
	results := make(chan error, attempts)
	for range attempts {
		go func() {
			_, err := store.Create(context.Background(), service.Meta{Name: "Concurrent Project"})
			results <- err
		}()
	}

	created := 0
	duplicates := 0
	for range attempts {
		err := <-results
		switch {
		case err == nil:
			created++
		case errors.Is(err, project.ErrNameAlreadyExists):
			duplicates++
		default:
			t.Fatalf("Create() error = %v", err)
		}
	}
	if created != 1 || duplicates != attempts-1 {
		t.Fatalf("created = %d, duplicates = %d; want 1 and %d", created, duplicates, attempts-1)
	}
}

func TestStoreAllowsReusingProjectNameAfterDelete(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	project, err := store.Create(context.Background(), service.Meta{Name: "Reusable Project"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(context.Background(), project.ID); err != nil {
		t.Fatal(err)
	}

	reused, err := store.Create(context.Background(), service.Meta{Name: "  reusable PROJECT  "})
	if err != nil {
		t.Fatalf("Create() after delete: %v", err)
	}
	if reused.Slug != project.Slug {
		t.Fatalf("reused slug = %q, want %q", reused.Slug, project.Slug)
	}
}

func TestStoreRecognizesEveryLegacyDuplicateName(t *testing.T) {
	dataDir := t.TempDir()
	workspaceRoot := t.TempDir()
	store, err := storage.NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}

	first, err := store.Create(context.Background(), service.Meta{Name: "Legacy Project"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(context.Background(), service.Meta{Name: "Different Project"})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate metadata written by an older release that allowed duplicate
	// display names, then reload the indexes from disk.
	second.Name = " legacy PROJECT "
	raw, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "projects", string(second.ID), "meta.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	store, err = storage.NewWithWorkspaceRoot(dataDir, workspaceRoot)
	if err != nil {
		t.Fatal(err)
	}

	assertDuplicate := func() {
		t.Helper()
		_, err := store.Create(context.Background(), service.Meta{Name: "Legacy Project"})
		if !errors.Is(err, project.ErrNameAlreadyExists) {
			t.Fatalf("Create() error = %v, want %v", err, project.ErrNameAlreadyExists)
		}
	}
	assertDuplicate()
	if err := store.Delete(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	assertDuplicate()
	if err := store.Delete(context.Background(), second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(context.Background(), service.Meta{Name: "Legacy Project"}); err != nil {
		t.Fatalf("Create() after deleting every duplicate: %v", err)
	}
}

func TestSlugCollisionDoesNotProduceReservedSeparator(t *testing.T) {
	store, err := storage.NewWithWorkspaceRoot(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := strings.Repeat("a", 29) + "-bc"
	for _, name := range []string{"first", "second"} {
		meta, err := store.Create(context.Background(), service.Meta{Name: name, Slug: base})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(meta.Slug, "--") || len(meta.Slug) > project.MaxSlugLen {
			t.Fatal(meta.Slug)
		}
		if name == "second" && meta.Slug != strings.Repeat("a", 29)+"-2" {
			t.Fatal(meta.Slug)
		}
	}
}
