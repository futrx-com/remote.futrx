package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// hostEnvironment is the process environment host convergence runs in and
// the host facts it depends on. infra/install.sh used to export these before
// running the convergence steps; install and update now set them in Go, so
// both run the same way.
type hostEnvironment struct {
	// installDir is the installed checkout.
	installDir string
	// root prefixes system files; "/" outside tests.
	root string
}

// supportedDistributions are the os-release IDs Remote installs on.
var supportedDistributions = []string{"ubuntu", "debian"}

// newHostEnvironment returns the environment of the installation at
// installDir on this host.
func newHostEnvironment(installDir string) hostEnvironment {
	return hostEnvironment{installDir: installDir, root: "/"}
}

// apply sets PATH and DEBIAN_FRONTEND for this process and its children.
// The managed host CLI directory comes first, so the host agent installer
// and the backend resolve the same executables and legacy or manually
// installed binaries cannot shadow Remote's pinned toolchain.
func (e hostEnvironment) apply() {
	os.Setenv("PATH", e.path())
	os.Setenv("DEBIAN_FRONTEND", "noninteractive")
}

// path is the PATH convergence runs with.
func (e hostEnvironment) path() string {
	return filepath.Join(e.installDir, "data", "host-clis", "bin") + ":" + systemPath
}

// distribution returns the os-release ID, failing on a host that is not
// Ubuntu or Debian.
func (e hostEnvironment) distribution() (string, error) {
	path := filepath.Join(e.root, osReleasePath)
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot detect distro — %s missing", osReleasePath)
	}
	defer file.Close()
	id := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		if value, ok := strings.CutPrefix(scanner.Text(), "ID="); ok {
			id = strings.Trim(value, `"'`)
		}
	}
	if !contains(supportedDistributions, id) {
		if id == "" {
			id = "unknown"
		}
		return "", fmt.Errorf("only Ubuntu/Debian supported (detected: %s).", id)
	}
	return id, nil
}
