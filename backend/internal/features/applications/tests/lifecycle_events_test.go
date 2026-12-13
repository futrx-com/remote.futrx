package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// svcPackageMarketplace publishes release "1" of each id, which is how a
// package reaches the package store: an administrator applies it from the
// marketplace.
func svcPackageMarketplace(ids ...string) *svcMarketplace {
	entries := map[string]service.MarketplaceEntry{}
	for _, id := range ids {
		entries[id] = svcRelease(id, "1")
	}
	return &svcMarketplace{entries: entries}
}

func TestApplicationInstanceLifecyclePublishesCommittedTransitions(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		scope     applications.Scope
		projectID string
	}{
		{name: "global", scope: applications.ScopeGlobal},
		{name: "project", scope: applications.ScopeProject, projectID: "project-1"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			application := service.Application{
				ID: "demo", Name: "Demo", Version: "1",
				Scopes: []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
				UI:     &service.ApplicationUI{},
			}
			store := &svcFakeStore{}
			publisher := &svcRecordingPublisher{}
			s := service.New(
				&svcSingleRegistry{application: application},
				store, nil, nil, nil,
				service.WithLifecyclePublisher(publisher),
			)
			ctx := context.Background()

			installed, err := s.Install(ctx, service.InstallRequest{
				ApplicationID: application.ID,
				Scope:         testCase.scope,
				ProjectID:     testCase.projectID,
			})
			if err != nil {
				t.Fatalf("install: %v", err)
			}
			// Same-state commands may reconverge runtime state, but they are not
			// another lifecycle transition and must not publish duplicates.
			if _, err := s.Start(ctx, installed.ID); err != nil {
				t.Fatalf("same-state start: %v", err)
			}
			if _, err := s.Stop(ctx, installed.ID); err != nil {
				t.Fatalf("stop: %v", err)
			}
			if _, err := s.Stop(ctx, installed.ID); err != nil {
				t.Fatalf("same-state stop: %v", err)
			}
			if _, err := s.Start(ctx, installed.ID); err != nil {
				t.Fatalf("start: %v", err)
			}
			if err := s.Uninstall(ctx, installed.ID); err != nil {
				t.Fatalf("uninstall: %v", err)
			}

			wantKinds := []string{"installed", "stopped", "started", "uninstalled"}
			if len(publisher.events) != len(wantKinds) {
				t.Fatalf("events = %+v, want kinds %v", publisher.events, wantKinds)
			}
			for index, kind := range wantKinds {
				event := publisher.events[index]
				if event.kind != kind || event.applicationID != "demo" ||
					event.instanceID != installed.ID || event.scope != string(testCase.scope) ||
					event.projectID != testCase.projectID {
					t.Fatalf("event %d = %+v", index, event)
				}
				if event.ctx != ctx {
					t.Fatalf("event %d did not retain the operation context", index)
				}
			}
		})
	}
}

func TestApplicationLifecycleDoesNotPublishFailedOperations(t *testing.T) {
	application := service.Application{
		ID: "demo", Name: "Demo", Version: "1", Scopes: []applications.Scope{applications.ScopeGlobal}, UI: &service.ApplicationUI{},
	}
	publisher := &svcRecordingPublisher{}
	store := &svcFakeStore{
		global: []applications.Instance{{
			ID: "instance-1", ApplicationID: "demo", Scope: applications.ScopeGlobal, Status: applications.StatusRunning,
		}},
		deleteErr: errors.New("disk full"),
	}
	s := service.New(
		&svcSingleRegistry{application: application},
		store, nil, nil, nil,
		service.WithLifecyclePublisher(publisher),
	)

	if err := s.Uninstall(context.Background(), "instance-1"); err == nil {
		t.Fatal("uninstall succeeded despite the store failure")
	}
	if len(publisher.events) != 0 {
		t.Fatalf("failed uninstall published events: %+v", publisher.events)
	}
}

// A package reaches the store only through the marketplace now, so the two
// uploads are two applications of the same published release.
func TestApplicationCatalogLifecycleDistinguishesAddUpdateAndDelete(t *testing.T) {
	publisher := &svcRecordingPublisher{}
	catalog := &svcRecordingCatalog{}
	s := service.New(
		&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil,
		service.WithPackageCatalog(catalog),
		service.WithMarketplace(svcPackageMarketplace("uploaded-app")),
		service.WithLifecyclePublisher(publisher),
	)
	ctx := context.Background()

	for range 2 {
		if _, err := svcApply(t, s, "uploaded-app", "1"); err != nil {
			t.Fatalf("upload: %v", err)
		}
	}
	if _, err := s.RemovePackage(ctx, service.RemovePackageRequest{ID: "uploaded-app"}); err != nil {
		t.Fatalf("remove: %v", err)
	}

	wantKinds := []string{"added", "updated", "deleted"}
	if len(publisher.events) != len(wantKinds) {
		t.Fatalf("events = %+v, want kinds %v", publisher.events, wantKinds)
	}
	for index, kind := range wantKinds {
		if event := publisher.events[index]; event.kind != kind || event.applicationID != "uploaded-app" {
			t.Fatalf("event %d = %+v", index, event)
		}
	}
}

func TestApplicationAddedPublishesEvenWhenUpgradeEnumerationFails(t *testing.T) {
	publisher := &svcRecordingPublisher{}
	s := service.New(
		&svcFakeRegistry{},
		&svcFakeStore{listAllErr: errors.New("cannot enumerate instances")},
		nil, nil, nil,
		service.WithPackageCatalog(&svcRecordingCatalog{}),
		service.WithMarketplace(svcPackageMarketplace("uploaded-app")),
		service.WithLifecyclePublisher(publisher),
	)

	if _, err := svcApply(t, s, "uploaded-app", "1"); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(publisher.events) != 1 || publisher.events[0].kind != "added" {
		t.Fatalf("events = %+v, want one added event", publisher.events)
	}
}

func TestPackageRemovalPublishesUninstallsBeforeDelete(t *testing.T) {
	publisher := &svcRecordingPublisher{}
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("uploaded-app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"project-1": {svcInstance("uploaded-app", "project-1", applications.StatusStopped)},
		},
	}
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{
		Package: applications.Package{ID: "uploaded-app", Name: "Uploaded App"},
	}}}
	s := service.New(
		&svcFakeRegistry{}, store, nil, nil, nil,
		service.WithPackageCatalog(catalog),
		service.WithLifecyclePublisher(publisher),
	)

	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{
		ID: "uploaded-app", UninstallInstalled: true,
	}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(publisher.events) != 3 {
		t.Fatalf("events = %+v, want two uninstalls then delete", publisher.events)
	}
	for index := 0; index < 2; index++ {
		if publisher.events[index].kind != "uninstalled" {
			t.Fatalf("event %d = %+v, want uninstall", index, publisher.events[index])
		}
	}
	if publisher.events[2].kind != "deleted" {
		t.Fatalf("last event = %+v, want delete", publisher.events[2])
	}
}
