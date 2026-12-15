package gotool

// goArchitectures maps a Debian architecture (dpkg --print-architecture) to
// the architecture in Go's official archive names.
var goArchitectures = map[string]string{
	"amd64":   "amd64",
	"arm64":   "arm64",
	"riscv64": "riscv64",
	"s390x":   "s390x",
	"i386":    "386",
	"armhf":   "armv6l",
	"ppc64el": "ppc64le",
}

// actionsArchitectures maps a Go architecture to the one the actions/go-versions
// manifest uses. Only these have GitHub-hosted archives.
var actionsArchitectures = map[string]string{
	"amd64": "x64",
	"arm64": "arm64",
}

// GoArch returns Go's name for the Debian architecture debian, or false when
// Go publishes no Linux toolchain for it.
func GoArch(debian string) (string, bool) {
	arch, ok := goArchitectures[debian]
	return arch, ok
}

// actionsArch returns the actions/go-versions name for the Go architecture,
// or false when GitHub hosts no archive for it.
func actionsArch(goArch string) (string, bool) {
	arch, ok := actionsArchitectures[goArch]
	return arch, ok
}
