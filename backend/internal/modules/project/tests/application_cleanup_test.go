package tests

import (
	"context"
	"testing"

	applications "github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// cleanupInstanceStore is an in-memory store for the application cleanup test.
type cleanupInstanceStore struct {
	instances map[string]applications.Instance
}

// ListGlobal returns no global instances.
func (store *cleanupInstanceStore) ListGlobal(context.Context) ([]applications.Instance, error) {
	return nil, nil
}

// ListProject returns the instances belonging to one project.
func (store *cleanupInstanceStore) ListProject(_ context.Context, id string) ([]applications.Instance, error) {
	var out []applications.Instance
	for _, instance := range store.instances {
		if instance.Scope == applications.ScopeProject && instance.ProjectID == id {
			out = append(out, instance)
		}
	}
	return out, nil
}

// ListAll returns every stored instance.
func (store *cleanupInstanceStore) ListAll(context.Context) ([]applications.Instance, error) {
	var out []applications.Instance
	for _, instance := range store.instances {
		out = append(out, instance)
	}
	return out, nil
}

// Get looks up an instance by ID.
func (store *cleanupInstanceStore) Get(_ context.Context, id string) (applications.Instance, bool, error) {
	instance, ok := store.instances[id]
	return instance, ok, nil
}

// Put stores an instance by ID.
func (store *cleanupInstanceStore) Put(_ context.Context, instance applications.Instance) error {
	store.instances[instance.ID] = instance
	return nil
}

// Delete removes an instance by ID.
func (store *cleanupInstanceStore) Delete(_ context.Context, id string) error {
	delete(store.instances, id)
	return nil
}

// cleanupTestRegistry supplies the application catalog needed by the service.
type cleanupTestRegistry struct{}

// List returns the cleanup test's application catalog.
func (cleanupTestRegistry) List() []applicationsservice.Application {
	return []applicationsservice.Application{{ID: "db"}}
}

// Get returns a catalog entry for the requested application.
func (cleanupTestRegistry) Get(id string) (applicationsservice.Application, bool) {
	return applicationsservice.Application{ID: id}, id == "db"
}

// UIAsset reports that the test catalog has no UI assets.
func (cleanupTestRegistry) UIAsset(string, string) ([]byte, bool) { return nil, false }

// TestProjectApplicationCleanupRemovesProjectInstances verifies project
// cleanup removes its installed application records and preserves other apps.
func TestProjectApplicationCleanupRemovesProjectInstances(t *testing.T) {
	store := &cleanupInstanceStore{instances: map[string]applications.Instance{}}
	for _, instance := range []applications.Instance{
		{ID: "project-app", ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "deadbeef"},
		{ID: "other-project-app", ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "feedface"},
	} {
		if err := store.Put(context.Background(), instance); err != nil {
			t.Fatal(err)
		}
	}
	svc := applicationsservice.New(cleanupTestRegistry{}, store, nil, nil, nil)
	if err := applicationsservice.NewProjectCleanup(svc).DeleteProjectApplications(context.Background(), "deadbeef"); err != nil {
		t.Fatal(err)
	}

	instances, err := store.ListProject(context.Background(), "deadbeef")
	if err != nil || len(instances) != 0 {
		t.Fatalf("deleted project instances = %v, %v", instances, err)
	}
	instances, err = store.ListProject(context.Background(), "feedface")
	if err != nil || len(instances) != 1 || instances[0].ID != "other-project-app" {
		t.Fatalf("other project instances = %v, %v", instances, err)
	}
}
