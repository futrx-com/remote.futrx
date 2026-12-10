package kimi

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Profile returns Kimi's provisioning policy. The returned value is a
// defensive copy so application wiring can compose profiles without mutating
// the provider's definition. Its host credential folder is the default host's
// (/root/.kimi-code/credentials); NewFactory replaces it with the folder of
// the host environment it is given.
func Profile() provisioning.Profile {
	return provisioning.Profile{
		ID: string(service.ProviderKimi),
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
				HostPath:                 kimiCredsDir(service.HostEnvironment{}),
				ContainerPath:            containerCredentialsDir,
				ContainerDirs:            []string{containerKimiHome, containerCredentialsDir},
				AllowContainerOnly:       true,
				MissingErrorFormat:       missingCredentialsFormat,
				SyncOnlyWhenHostHasFiles: true,
				SyncUnavailableIsNoop:    true,
			},
			SeedOnLaunch: false,
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "kimi-home",
			HostDirectory: "kimi",
			ContainerPath: containerKimiHome,
		}},
	}
}
