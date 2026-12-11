package antigravity

import (
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// cliSpec returns how agy is installed: the pinned release, fetched by
// installScript, with its version checked and reported.
func cliSpec() provisioning.CLISpec {
	version := provisioning.MustCLIVersion("ANTIGRAVITY_CLI_VERSION")
	return provisioning.CLISpec{
		Name:               "antigravity",
		ImageLabel:         "antigravity",
		Binary:             "agy",
		VersionArgs:        []string{"--version"},
		Version:            version,
		ReportVersion:      true,
		CheckVersion:       true,
		VerifyAfterInstall: true,
		InstallMode:        provisioning.InstallWithScript,
		InstallScript: installScript(
			version,
			provisioning.MustPin("ANTIGRAVITY_LINUX_X64_SHA512"),
			provisioning.MustPin("ANTIGRAVITY_LINUX_ARM64_SHA512"),
		),
		InstallTimeout: 8 * time.Minute,
		WaitTimeout:    5 * time.Minute,
	}
}

// installScript downloads the pinned agy release for the target execution
// environment's architecture, verifies its repository-pinned checksum, and installs
// the path supplied by the execution environment. Container builds retain the
// /usr/local/bin/agy default. It never consults Antigravity's moving latest
// manifest.
func installScript(version, linuxX64SHA512, linuxARM64SHA512 string) string {
	return fmt.Sprintf(`set -euo pipefail
install_path="${FUTRX_HOST_CLI_INSTALL_PATH:-/usr/local/bin/agy}"
if [ -x "$install_path" ] && [ "$("$install_path" --version 2>/dev/null)" = %[1]q ]; then
    exit 0
fi
case "$(uname -m)" in
    x86_64|amd64)
        asset="agy_cli_linux_x64.tar.gz"
        sha512=%[3]q
        ;;
    aarch64|arm64)
        asset="agy_cli_linux_arm64.tar.gz"
        sha512=%[4]q
        ;;
    *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac
url="%[2]s/%[1]s/${asset}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "$url" -o "$tmp/agy.tar.gz"
echo "${sha512}  $tmp/agy.tar.gz" | sha512sum -c - >/dev/null
tar -xzf "$tmp/agy.tar.gz" -C "$tmp" antigravity
install -d -m 0755 "$(dirname "$install_path")"
install -m 0755 "$tmp/antigravity" "$install_path"
"$install_path" --version`, version, releaseBaseURL, linuxX64SHA512, linuxARM64SHA512)
}
