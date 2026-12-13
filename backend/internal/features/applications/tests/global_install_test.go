package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func TestGlobalInstallPlacement(t *testing.T) {
	for _, tc := range []struct {
		name             string
		insideContainers bool
		wantGlobal       int
		wantPerProject   int
	}{
		{name: "inside every project container", insideContainers: true, wantPerProject: 1},
		{name: "dedicated container", insideContainers: false, wantGlobal: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := svcDatabaseApplication("1")
			app.GloballyInstalledInsideContainers = tc.insideContainers
			store := &svcFakeStore{}
			projects := &svcStaticProjects{projectIDs: []string{"p1", "p2"}}
			s := service.New(&svcSingleRegistry{application: app}, store, &svcRecordingInstaller{}, projects, &svcCountingAllocator{})

			if _, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}); err != nil {
				t.Fatal(err)
			}

			if got := len(store.global); got != tc.wantGlobal {
				t.Errorf("global instances = %d, want %d", got, tc.wantGlobal)
			}
			for _, projectID := range projects.projectIDs {
				if got := len(store.byProject[projectID]); got != tc.wantPerProject {
					t.Errorf("project %s instances = %d, want %d", projectID, got, tc.wantPerProject)
				}
			}
			if !tc.insideContainers && store.global[0].ContainerName != applications.AppContainerPrefix+store.global[0].ID {
				t.Errorf("dedicated container = %q", store.global[0].ContainerName)
			}
		})
	}
}

// A global install into project containers needs the project directory, and
// stops at the first project it cannot read or reach.
func TestGlobalInstallIntoProjectsRequiresTheProjectDirectory(t *testing.T) {
	app := svcDatabaseApplication("1")
	app.GloballyInstalledInsideContainers = true
	request := service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}

	withoutProjects := service.New(&svcSingleRegistry{application: app}, &svcFakeStore{}, &svcRecordingInstaller{}, nil, &svcCountingAllocator{})
	if _, err := withoutProjects.Install(context.Background(), request); !errors.Is(err, applications.ErrUnavailable) {
		t.Fatalf("install without projects = %v, want ErrUnavailable", err)
	}

	unreadable := service.New(&svcSingleRegistry{application: app}, &svcFakeStore{}, &svcRecordingInstaller{},
		&svcStaticProjects{listErr: svcErr}, &svcCountingAllocator{})
	if _, err := unreadable.Install(context.Background(), request); !errors.Is(err, svcErr) {
		t.Fatalf("install with an unreadable project list = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := &svcFakeStore{}
	cancelled := service.New(&svcSingleRegistry{application: app}, store, &svcRecordingInstaller{},
		&svcStaticProjects{projectIDs: []string{"p1"}}, &svcCountingAllocator{})
	if _, err := cancelled.Install(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled install = %v", err)
	}
	if store.putCount() != 0 {
		t.Fatal("a cancelled global install recorded an instance")
	}
}
