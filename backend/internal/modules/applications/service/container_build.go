package service

import (
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// containerBuildTarget is one program the container build installs: the
// command name and the Go package it is built from.
type containerBuildTarget struct {
	command string
	target  string
}

// containerBuildScript generates the development installer for
// backend/container/ source. It installs the pinned Go toolchain and builds
// the commands on the target architecture. Runtime releases use
// installPrograms with verified binaries.
func containerBuildScript(applicationID, buildVersion string, commands []string) []byte {
	marker := fmt.Sprintf("%s/%s.build", applications.ContainerBuildMarkerDir, applicationID)

	var out strings.Builder
	out.WriteString("set -euo pipefail\n")
	fmt.Fprintf(&out, "APP_BUILD_VERSION=%s\n", shellQuote(buildVersion))
	fmt.Fprintf(&out, "APP_BUILD_MARKER=%s\n", shellQuote(marker))
	out.WriteString("export APP_BUILD_VERSION\n")
	out.WriteString(`APP_CONTAINER_SOURCE="${APP_PACKAGE_DIR:?container source was not staged}/` + applications.InfraPayloadRoot + `"
export APP_CONTAINER_SOURCE

if [ "$(cat "$APP_BUILD_MARKER" 2>/dev/null || true)" != "$APP_BUILD_VERSION" ]; then
`)
	out.WriteString(ContainerGoBootstrap(applications.ContainerGoRoot, containerGoPins()))
	out.WriteString(`
  APP_BUILD_DIR="$(mktemp -d)"
  trap 'rm -rf -- "$APP_BUILD_DIR"' EXIT
`)
	for _, build := range containerBuildTargets(applicationID, commands) {
		output := `"$APP_BUILD_DIR"/` + shellQuote(build.command)
		fmt.Fprintf(&out, "  printf 'Building application program %%s\\n' %s\n", shellQuote(build.command))
		fmt.Fprintf(&out,
			"  (cd \"$APP_CONTAINER_SOURCE\" && CGO_ENABLED=0 \"$GOROOT_DIR/bin/go\" build -v"+
				" -mod=mod -buildvcs=false -trimpath"+
				" -ldflags \"-s -w -X main.version=$APP_BUILD_VERSION\""+
				" -o %s %s)\n",
			output, shellQuote(build.target))
		writeContainerCommand(&out, applicationID, build.command, output)
	}
	fmt.Fprintf(&out, `
  mkdir -p %s
  printf '%%s\n' "$APP_BUILD_VERSION" >"$APP_BUILD_MARKER"
fi
`, shellQuote(applications.ContainerBuildMarkerDir))
	return []byte(out.String())
}

// containerBuildTargets keeps root programs distinct from programs discovered
// below cmd/. A command is allowed to have the same name as its application;
// its source location, not its name, decides which Go package is built.
func containerBuildTargets(applicationID string, commands []string) []containerBuildTarget {
	if len(commands) == 0 {
		return []containerBuildTarget{{command: applicationID, target: "."}}
	}
	targets := make([]containerBuildTarget, 0, len(commands))
	for _, command := range commands {
		targets = append(targets, containerBuildTarget{
			command: command,
			target:  "./cmd/" + command,
		})
	}
	return targets
}

// shellQuote renders a value as a single-quoted shell word. Everything it is
// given here is server-derived, but the binaries and versions it interpolates
// end up in a root shell inside a container, so nothing reaches one unquoted.
func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}
