package service

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// containerGoBootstrapTemplate supplies the toolchain installer for
// development container builds.
//
//go:embed container_go_bootstrap.sh
var containerGoBootstrapTemplate string

// ContainerGoBootstrap prepares the pinned development toolchain under goRoot.
// It verifies the architecture-specific ZIP digest and swaps versions under a
// lock so an interrupted download preserves the previous installation.
func ContainerGoBootstrap(goRoot string, moduleSHA256 map[string]string) string {
	var cases strings.Builder
	for _, arch := range []string{"amd64", "arm64"} {
		fmt.Fprintf(&cases, "      %s) MODULE_SHA=%s ;;\n", arch, shellQuote(moduleSHA256[arch]))
	}
	return strings.NewReplacer(
		"__GO_ROOT__", shellQuote(goRoot),
		"__GO_VERSION__", shellQuote(applications.ContainerGoVersion),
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
