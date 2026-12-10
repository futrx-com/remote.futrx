package kimi

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestProfilePreservesKimiProvisioningPolicy(t *testing.T) {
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

	if got := Profile(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Profile() = %#v, want %#v", got, want)
	}
}

func TestProfileReturnsDefensiveCopy(t *testing.T) {
	profile := Profile()
	profile.Credentials.Directory.ContainerDirs[0] = "/changed"
	profile.PersistentState[0].ContainerPath = "/changed"

	if got := Profile().Credentials.Directory.ContainerDirs[0]; got != containerKimiHome {
		t.Fatalf("Profile() retained caller mutation: %q", got)
	}
	if got := Profile().PersistentState[0].ContainerPath; got != containerKimiHome {
		t.Fatalf("Profile() retained persistent-state mutation: %q", got)
	}
}

func TestFactoryProfileHostCredentialsFollowHostEnvironment(t *testing.T) {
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
			factory, err := NewFactory(testHost())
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
			runtime, err := catalog.Build(module.BuildDependencies{CredentialSyncTimeout: time.Second})
			if err != nil {
				t.Fatal(err)
			}
			provider := runtime.Lookup(service.ProviderKimi).(*Provider)
			if got := provider.profile.Credentials.Directory.HostPath; got != tc.want {
				t.Fatalf("provider profile host credentials = %q, want %q", got, tc.want)
			}
		})
	}
	if got := Profile().Credentials.Directory.HostPath; got != "/root/.kimi-code/credentials" {
		t.Fatalf("NewFactory changed Profile()'s default host credentials: %q", got)
	}
}
