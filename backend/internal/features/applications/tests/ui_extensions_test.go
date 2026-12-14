package tests

import (
	"context"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func svcInstance(applicationID, projectID string, status applications.InstanceStatus) applications.Instance {
	scope := applications.Scope(applications.ScopeGlobal)
	if projectID != "" {
		scope = applications.ScopeProject
	}
	return applications.Instance{
		ID:            applicationID + "-" + projectID,
		ApplicationID: applicationID,
		Scope:         scope,
		ProjectID:     projectID,
		Status:        status,
	}
}

// svcUIExtensions lists the extensions an administrator who can see exactly
// projectIDs loads.
func svcUIExtensions(store *svcFakeStore, registry *svcFakeRegistry, projectIDs []string) ([]service.UIExtension, error) {
	accounts := &svcAccounts{registered: map[string]bool{"admin@example.com": true}, admin: map[string]bool{"admin@example.com": true}}
	directory := &svcProjectDirectory{}
	for _, id := range projectIDs {
		directory.all = append(directory.all, project.Meta{ID: project.ID(id), Slug: id})
	}
	s := service.New(registry, store, nil, nil, nil, service.WithProjectVisibility(accounts, directory))
	return s.VisibleUIExtensions(context.Background(), svcCaller("admin@example.com", true))
}

func TestUIExtensionsReportsInstallScope(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("global-app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstance("project-app", "p1", applications.StatusRunning)},
			"p2": {svcInstance("other-app", "p2", applications.StatusRunning)},
		},
	}
	registry := &svcFakeRegistry{withUI: []string{"global-app", "project-app", "other-app"}}

	got, err := svcUIExtensions(store, registry, []string{"p1", "p2"})
	if err != nil {
		t.Fatalf("UIExtensions: %v", err)
	}

	want := map[string]service.UIExtension{
		"global-app":  {Global: true},
		"project-app": {ProjectIDs: []string{"p1"}},
		"other-app":   {ProjectIDs: []string{"p2"}},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d extensions, want %d: %+v", len(got), len(want), got)
	}
	for _, ext := range got {
		expected, ok := want[ext.Application.ID]
		if !ok {
			t.Errorf("unexpected extension %s", ext.Application.ID)
			continue
		}
		if ext.Global != expected.Global {
			t.Errorf("%s global = %v, want %v", ext.Application.ID, ext.Global, expected.Global)
		}
		if !reflect.DeepEqual(ext.ProjectIDs, expected.ProjectIDs) {
			t.Errorf("%s projects = %v, want %v", ext.Application.ID, ext.ProjectIDs, expected.ProjectIDs)
		}
	}
}

// One application can be installed in several places at once; the union of those
// installs is what decides where it applies.
func TestUIExtensionsUnionsEveryInstallOfOneApplication(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstance("app", "p1", applications.StatusRunning)},
			"p2": {svcInstance("app", "p2", applications.StatusRunning)},
		},
	}
	registry := &svcFakeRegistry{withUI: []string{"app"}}

	got, err := svcUIExtensions(store, registry, []string{"p1", "p2"})
	if err != nil {
		t.Fatalf("UIExtensions: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want one entry per application, got %+v", got)
	}
	if !got[0].Global {
		t.Error("want global = true")
	}
	if !reflect.DeepEqual(got[0].ProjectIDs, []string{"p1", "p2"}) {
		t.Errorf("projects = %v, want [p1 p2]", got[0].ProjectIDs)
	}
}

// A project the caller cannot see is never passed in, so its installs must not
// reach them — this is the membership boundary, enforced by the caller.
func TestUIExtensionsIgnoresProjectsNotAskedFor(t *testing.T) {
	store := &svcFakeStore{
		byProject: map[string][]applications.Instance{
			"mine":         {svcInstance("app", "mine", applications.StatusRunning)},
			"someone-else": {svcInstance("secret-app", "someone-else", applications.StatusRunning)},
		},
	}
	registry := &svcFakeRegistry{withUI: []string{"app", "secret-app"}}

	got, err := svcUIExtensions(store, registry, []string{"mine"})
	if err != nil {
		t.Fatalf("UIExtensions: %v", err)
	}
	if len(got) != 1 || got[0].Application.ID != "app" {
		t.Fatalf("want only the caller's own project extension, got %+v", got)
	}
}

func TestUIExtensionsSkipsStoppedAndUIlessApplications(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{
			svcInstance("stopped-app", "", applications.StatusStopped),
			svcInstance("failed-app", "", applications.StatusError),
			svcInstance("no-ui-app", "", applications.StatusRunning),
			svcInstance("unknown-app", "", applications.StatusRunning),
			svcInstance("running-app", "", applications.StatusRunning),
		},
	}
	registry := &svcFakeRegistry{
		withUI:    []string{"stopped-app", "failed-app", "running-app"},
		withoutUI: []string{"no-ui-app"},
	}

	got, err := svcUIExtensions(store, registry, nil)
	if err != nil {
		t.Fatalf("UIExtensions: %v", err)
	}
	if len(got) != 1 || got[0].Application.ID != "running-app" {
		t.Fatalf("want only the running UI application, got %+v", got)
	}
}

// An extension addresses its backends by instance, each listed once even when
// the store reports the same installation through two lists.
func TestUIExtensionsListEachBackendInstanceOnce(t *testing.T) {
	shared := svcInstance("app", "p1", applications.StatusRunning)
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("app", "", applications.StatusRunning), shared},
		byProject: map[string][]applications.Instance{
			"p1": {shared},
		},
	}
	registry := &svcFakeRegistry{withBackend: []string{"app"}}

	got, err := svcUIExtensions(store, registry, []string{"p1"})
	if err != nil {
		t.Fatalf("UIExtensions: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("extensions = %+v", got)
	}
	want := []service.BackendInstance{
		{InstanceID: "app-", Scope: applications.ScopeGlobal},
		{InstanceID: "app-p1", Scope: applications.ScopeProject, ProjectID: "p1"},
	}
	if !reflect.DeepEqual(got[0].Backends, want) {
		t.Fatalf("backends = %+v, want %+v", got[0].Backends, want)
	}
}

func TestUIExtensionsReportStoreFailures(t *testing.T) {
	registry := &svcFakeRegistry{withUI: []string{"app"}}
	for name, store := range map[string]*svcFakeStore{
		"global":  {listGlobalErr: svcErr},
		"project": {listProjectErr: svcErr},
	} {
		if _, err := svcUIExtensions(store, registry, []string{"p1"}); !errors.Is(err, svcErr) {
			t.Errorf("%s list failure = %v", name, err)
		}
	}
}
