package service

import (
	_ "embed"
	"fmt"
	"strings"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
)

// containerGoBootstrapTemplate installs the pinned Go toolchain inside a
// container. ContainerGoBootstrap fills in its placeholders.
//
//go:embed container_go_bootstrap.sh
var containerGoBootstrapTemplate string

// ContainerGoBootstrap returns the shell fragment of a generated container
// build that installs Go constants.ApplicationContainerGoVersion under goRoot
// unless that version is already there. It downloads the toolchain module ZIP
// for the container's architecture once, refuses it unless it hashes to that
// architecture's digest in moduleSHA256, and swaps it in under a lock, so a
// failed or interrupted attempt leaves the previous toolchain in place.
func ContainerGoBootstrap(goRoot string, moduleSHA256 map[string]string) string {
	var cases strings.Builder
	for _, arch := range []string{"amd64", "arm64"} {
		fmt.Fprintf(&cases, "      %s) MODULE_SHA=%s ;;\n", arch, shellQuote(moduleSHA256[arch]))
	}
	return strings.NewReplacer(
		"__GO_ROOT__", shellQuote(goRoot),
		"__GO_VERSION__", shellQuote(configconstants.ApplicationContainerGoVersion),
		"__PINS__", cases.String(),
	).Replace(containerGoBootstrapTemplate)
}

// containerGoPins returns the pinned toolchain module digests by
// architecture.
func containerGoPins() map[string]string {
	return map[string]string{
		"amd64": applications.ContainerGoModuleSHA256AMD64,
		"arm64": applications.ContainerGoModuleSHA256ARM64,
	}
}
