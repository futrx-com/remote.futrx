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

// kimiProfile returns the provisioning profile Kimi's factory registers for
// host.
func kimiProfile(t *testing.T, host service.HostEnvironment) provisioning.Profile {
	t.Helper()
	factory, err := kimi.NewFactory(host)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Profiles()[0]
}

// The profile the bridge derives from Kimi's manifest is the provisioning
// policy Kimi always had: the npm CLI, its login folder copied both ways,
// and its home kept across container replacement.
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
	if got := kimiProfile(t, service.HostEnvironment{Home: "/root"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Kimi's profile = %#v, want %#v", got, want)
	}
}

// kimiContainerHome is KIMI_CODE_HOME inside a project container.
const kimiContainerHome = "/root/.kimi-code"

// Each profile the catalog hands out is a copy its caller may change.
func TestKimiProfileReturnsDefensiveCopy(t *testing.T) {
	profile := kimiProfile(t, service.HostEnvironment{Home: "/root"})
	profile.Credentials.Directory.ContainerDirs[0] = "/changed"
	profile.PersistentState[0].ContainerPath = "/changed"
	again := kimiProfile(t, service.HostEnvironment{Home: "/root"})
	if got := again.Credentials.Directory.ContainerDirs[0]; got != kimiContainerHome {
		t.Fatalf("the profile kept a caller's change: %q", got)
	}
	if got := again.PersistentState[0].ContainerPath; got != kimiContainerHome {
		t.Fatalf("the profile kept a caller's persistent-state change: %q", got)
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
			if seeded := containers.synced.seeded; len(seeded) != 1 || seeded[0].Directory == nil || seeded[0].Directory.HostPath != tc.want {
				t.Fatalf("credentials copied in = %+v", seeded)
			}
			if synced := containers.synced.specs; len(synced) != 1 || synced[0].Directory == nil {
				t.Fatalf("credentials copied back = %+v", synced)
			}
			if got := containers.synced.specs[0].Directory.HostPath; got != tc.want {
				t.Fatalf("provider profile host credentials = %q, want %q", got, tc.want)
			}
		})
	}
}
