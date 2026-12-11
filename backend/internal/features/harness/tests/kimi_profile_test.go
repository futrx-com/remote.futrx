package tests

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestKimiProfilePreservesKimiProvisioningPolicy(t *testing.T) {
	want := provisioning.Profile{
		ID: "kimi",
		CLI: provisioning.CLISpec{
			Name:               "kimi",
			ImageLabel:         "kimi-code",
			Binary:             "kimi",
			VersionArgs:        []string{"--version"},
			PackageName:        "@moonshot-ai/kimi-code",
			Version:            provisioning.MustCLIVersion("KIMI_CODE_VERSION"),
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        provisioning.InstallWithImageRepair,
			InstallTimeout:     8 * time.Minute,
			WaitTimeout:        5 * time.Minute,
		},
		Credentials: provisioning.CredentialSpec{
			Name: "kimi",
			Directory: &provisioning.CredentialDirectory{
				HostPath:                 "/root/.kimi-code/credentials",
				ContainerPath:            "/root/.kimi-code/credentials",
				ContainerDirs:            []string{"/root/.kimi-code", "/root/.kimi-code/credentials"},
				AllowContainerOnly:       true,
				MissingErrorFormat:       "kimi not authenticated — run `kimi login` on the host or in container %s",
				SyncOnlyWhenHostHasFiles: true,
				SyncUnavailableIsNoop:    true,
			},
			SeedOnLaunch: false,
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "kimi-home",
			HostDirectory: "kimi",
			ContainerPath: "/root/.kimi-code",
		}},
	}

	if got := kimi.Profile(); !reflect.DeepEqual(got, want) {
		t.Fatalf("kimi.Profile() = %#v, want %#v", got, want)
	}
}

// kimiContainerHome is KIMI_CODE_HOME inside a project container.
const kimiContainerHome = "/root/.kimi-code"

func TestKimiProfileReturnsDefensiveCopy(t *testing.T) {
	profile := kimi.Profile()
	profile.Credentials.Directory.ContainerDirs[0] = "/changed"
	profile.PersistentState[0].ContainerPath = "/changed"

	if got := kimi.Profile().Credentials.Directory.ContainerDirs[0]; got != kimiContainerHome {
		t.Fatalf("kimi.Profile() retained caller mutation: %q", got)
	}
	if got := kimi.Profile().PersistentState[0].ContainerPath; got != kimiContainerHome {
		t.Fatalf("kimi.Profile() retained persistent-state mutation: %q", got)
	}
}

func TestKimiFactoryProfileHostCredentialsFollowHostEnvironment(t *testing.T) {
	home := t.TempDir()
	kimiHome := filepath.Join(t.TempDir(), "kimi-state")
	for _, tc := range []struct {
		name     string
		home     string
		kimiHome string
		want     string
	}{
		{"default host", "/root", "", "/root/.kimi-code/credentials"},
		{"HOME", home, "", filepath.Join(home, ".kimi-code", "credentials")},
		{"KIMI_CODE_HOME over HOME", home, kimiHome, filepath.Join(kimiHome, "credentials")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", tc.home)
			t.Setenv("KIMI_CODE_HOME", tc.kimiHome)
			factory, err := kimi.NewFactory(kimiTestHost())
			if err != nil {
				t.Fatal(err)
			}
			catalog, err := module.NewCatalog(factory)
			if err != nil {
				t.Fatal(err)
			}
			if got := catalog.Profiles()[0].Credentials.Directory.HostPath; got != tc.want {
				t.Fatalf("catalog profile host credentials = %q, want %q", got, tc.want)
			}
			// The provider's own profile names the host credentials a project
			// run copies its refreshed login back to.
			kimiInstallRecordingCLI(t)
			containers := &kimiFakeContainers{}
			runtime, err := catalog.Build(module.BuildDependencies{
				Projects: kimiFakeProjects{project: service.Project{
					ID:            "project",
					ContainerName: "profile-project",
					Status:        service.ProjectStatusRunning,
				}},
				Containers:            containers.dependencies(),
				AccountAuthorizer:     &kimiRunAccountAuthorizer{allowChecks: 2},
				CredentialSyncTimeout: time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			provider := runtime.Lookup(service.ProviderKimi)
			if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "project", Prompt: "refresh"}, nil); err != nil {
				t.Fatal(err)
			}
			if synced := containers.synced.specs; len(synced) != 1 || synced[0].Directory == nil {
				t.Fatalf("credentials copied back = %+v", synced)
			}
			if got := containers.synced.specs[0].Directory.HostPath; got != tc.want {
				t.Fatalf("provider profile host credentials = %q, want %q", got, tc.want)
			}
		})
	}
	if got := kimi.Profile().Credentials.Directory.HostPath; got != "/root/.kimi-code/credentials" {
		t.Fatalf("NewFactory changed kimi.Profile()'s default host credentials: %q", got)
	}
}
