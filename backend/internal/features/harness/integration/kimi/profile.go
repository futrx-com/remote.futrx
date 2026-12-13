package kimi

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// cliSpec returns how Kimi Code is installed: the pinned npm package, with
// its version checked and reported, repaired in containers by rerunning the
// base image's recipe.
func cliSpec() provisioning.CLISpec {
	return provisioning.CLISpec{
		Name:               "kimi",
		ImageLabel:         "kimi-code",
		Binary:             binary,
		VersionArgs:        []string{"--version"},
		PackageName:        "@moonshot-ai/kimi-code",
		Version:            provisioning.MustCLIVersion("KIMI_CODE_VERSION"),
		ReportVersion:      true,
		CheckVersion:       true,
		VerifyAfterInstall: true,
		InstallMode:        provisioning.InstallWithImageRepair,
		InstallTimeout:     8 * time.Minute,
		WaitTimeout:        5 * time.Minute,
	}
}
