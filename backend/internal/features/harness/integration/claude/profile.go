package claude

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// cliSpec returns how Claude Code is installed: the pinned npm package, with
// its version checked and reported, and verified after each install.
func cliSpec() provisioning.CLISpec {
	return provisioning.CLISpec{
		Name:               "Claude Code",
		ImageLabel:         "claude-code",
		Binary:             binary,
		VersionArgs:        []string{"--version"},
		PackageName:        "@anthropic-ai/claude-code",
		Version:            provisioning.MustCLIVersion("CLAUDE_CODE_VERSION"),
		ReportVersion:      true,
		CheckVersion:       true,
		VerifyAfterInstall: true,
		InstallMode:        provisioning.InstallWithNPM,
		InstallTimeout:     5 * time.Minute,
		WaitTimeout:        2 * time.Minute,
	}
}
