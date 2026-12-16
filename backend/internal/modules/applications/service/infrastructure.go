package service

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// applicationInfrastructure is the complete container-side capability derived
// from one application package. Keeping the correlated values together avoids
// positional return values drifting as capability discovery evolves.
type applicationInfrastructure struct {
	installPath string
	script      []byte
	container   *ApplicationContainer
}

// validateInfraScriptPath rejects manifest script paths outside the capability's
// directory. Callers choose the label so install and uninstall retain their
// distinct error messages and established validation order.
func validateInfraScriptPath(scriptPath, operation string) error {
	if scriptPath != "" && (!fs.ValidPath(scriptPath) || !strings.HasPrefix(scriptPath, "infra/")) {
		return fmt.Errorf("%s script must be inside infra/", operation)
	}
	return nil
}

// loadApplicationInfrastructure discovers and prepares an application's
// container-side capability. An explicit manifest path is required to exist.
// Preinstall runs first, followed by managed command installation and then
// the optional custom script. Only development trees build from source.
func loadApplicationInfrastructure(catalog fs.FS, root, applicationID, applicationVersion, configuredPath string, preinstall []byte, programs map[string][]byte) (applicationInfrastructure, error) {
	installPath := configuredPath
	if installPath == "" {
		installPath = applications.DefaultInstallScript
	}

	script, err := fs.ReadFile(catalog, path.Join(root, installPath))
	if errors.Is(err, fs.ErrNotExist) && configuredPath == "" {
		script = nil
		installPath = ""
		err = nil
	}
	if err != nil {
		return applicationInfrastructure{}, fmt.Errorf("read install script %q: %w", installPath, err)
	}

	var container *containerSource
	if len(programs) > 0 {
		container, err = packContainerFiles(programs, "bin/container", true)
		if err != nil {
			return applicationInfrastructure{}, fmt.Errorf("container binaries: %w", err)
		}
	} else if programs == nil {
		// Only development trees lack a verified command map. A signed
		// host-only release has an empty map and needs no container build.
		container, err = packContainerSource(catalog, root, applicationID)
		if err != nil {
			return applicationInfrastructure{}, fmt.Errorf("container source: %w", err)
		}
	}
	if container == nil {
		script, err = withInfraPayload(catalog, root, withPreinstall(preinstall, script))
		if err != nil {
			return applicationInfrastructure{}, fmt.Errorf("infra payload: %w", err)
		}
		return applicationInfrastructure{
			installPath: installPath,
			script:      script,
		}, nil
	}
	if _, err := fs.Stat(catalog, path.Join(root, "infra", "payload.tar.gz")); err == nil {
		if len(programs) > 0 {
			return applicationInfrastructure{}, fmt.Errorf("bin/container and infra/payload.tar.gz cannot both be present")
		}
		return applicationInfrastructure{}, fmt.Errorf("backend/container and infra/payload.tar.gz cannot both be present")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return applicationInfrastructure{}, fmt.Errorf("inspect infra payload: %w", err)
	}

	buildVersion := deriveContainerBuildVersion(applicationVersion, container.digest)
	var combined []byte
	if len(programs) > 0 {
		combined = installPrograms(applicationID, buildVersion, container.commands, preinstall, script)
	} else {
		prologue := containerBuildScript(applicationID, buildVersion, container.commands)
		combined = withPreinstall(preinstall, append(prologue, script...))
	}
	return applicationInfrastructure{
		installPath: installPath,
		script:      stageInfraPayload(container.payload, combined),
		container: &ApplicationContainer{
			Commands:     append([]string(nil), container.commands...),
			SourceDigest: container.digest,
			BuildVersion: buildVersion,
		},
	}, nil
}

// deriveContainerBuildVersion combines the optional manifest version with the
// first 16 hex digits of the container payload input digest.
func deriveContainerBuildVersion(applicationVersion, digest string) string {
	if applicationVersion == "" {
		return digest[:16]
	}
	return applicationVersion + "+" + digest[:16]
}

// withPreinstall runs preinstall ahead of script. It runs in a subshell so an
// `exit 0` or a changed directory or shell option in it cannot end or alter
// the install; a failure still stops the install before anything is built.
func withPreinstall(preinstall, script []byte) []byte {
	if len(preinstall) == 0 {
		return script
	}
	var out bytes.Buffer
	out.WriteString("set -euo pipefail\n(\n")
	out.Write(preinstall)
	out.WriteString("\n)\n")
	out.Write(script)
	return out.Bytes()
}
