// Package hostcli converges the host-side harness CLIs declared by the module
// catalog. Provider profiles own package names, scripts, binaries, and pins;
// this package owns only the common installation policy.
package hostcli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	output "github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

var semanticVersionPattern = regexp.MustCompile(`(?:^|[^0-9A-Za-z])v?([0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)(?:$|[^0-9A-Za-z.-])`)

// Runtime is the host command surface needed by Installer. Keeping command
// execution behind this port makes convergence deterministic in tests.
type Runtime interface {
	CommandExists(executablePath string) bool
	ExecutablePath(binary string) string
	Version(context.Context, string, ...string) (string, error)
	InstallNPM(context.Context, string, string) (string, error)
	InstallScript(context.Context, string, string) (string, error)
}

// Result describes one converged CLI without exposing provider-specific
// installation details to the infrastructure entry point.
type Result struct {
	Provider        string
	Name            string
	Version         string
	DetectedVersion string
	VersionChecked  bool
	Changed         bool
}

// Installer makes sure each host-side harness CLI is installed at its pinned
// version under one managed prefix and that PATH resolves its binary there.
type Installer struct {
	runtime        Runtime
	versionTimeout time.Duration
	managedPrefix  string
}

// New creates the host CLI convergence workflow with the application-wide
// deadline used for each version probe and the application-owned prefix where
// every host CLI must be installed. Keeping all installer modes behind one
// prefix makes installation, verification, and runtime PATH resolution agree.
func New(runtime Runtime, versionTimeout time.Duration, managedPrefix string) *Installer {
	return &Installer{
		runtime:        runtime,
		versionTimeout: versionTimeout,
		managedPrefix:  filepath.Clean(managedPrefix),
	}
}

// EnsureAll converges every host profile in catalog order. Installations run
// sequentially because every installer mode shares one managed prefix.
func (i *Installer) EnsureAll(ctx context.Context, profiles []provisioning.Profile) ([]Result, error) {
	if i == nil || i.runtime == nil {
		return nil, errors.New("host agent CLI runtime is unavailable")
	}
	if i.versionTimeout <= 0 {
		return nil, errors.New("host agent CLI version timeout must be positive")
	}
	if !filepath.IsAbs(i.managedPrefix) || i.managedPrefix == string(filepath.Separator) {
		return nil, errors.New("host agent CLI managed prefix must be an absolute path below root")
	}
	results := make([]Result, 0, len(profiles))
	for _, profile := range profiles {
		result, err := i.ensure(ctx, profile)
		if err != nil {
			return nil, fmt.Errorf("converge host agent %q: %w", profile.ID, err)
		}
		results = append(results, result)
	}
	return results, nil
}

// ensure converges one profile's CLI: if the managed executable is already
// ready it only checks PATH resolution; otherwise it installs with npm or the
// profile's script under the install timeout, re-probes the version (failing
// on a mismatch only when VerifyAfterInstall is set), and checks PATH
// resolution. The Result reports the detected version and whether it installed.
func (i *Installer) ensure(ctx context.Context, profile provisioning.Profile) (Result, error) {
	spec := profile.CLI
	if spec.Binary == "" || filepath.Base(spec.Binary) != spec.Binary || spec.Binary == "." || spec.Binary == ".." {
		return Result{}, errors.New("host agent CLI binary must be a plain file name")
	}
	managedExecutable := filepath.Join(i.managedPrefix, "bin", spec.Binary)
	result := Result{
		Provider:       profile.ID,
		Name:           spec.Name,
		Version:        spec.Version,
		VersionChecked: spec.CheckVersion,
	}
	ready, detected := i.ready(ctx, spec, managedExecutable)
	result.DetectedVersion = detected
	if ready {
		if err := i.requireManagedResolution(spec.Binary, managedExecutable); err != nil {
			return Result{}, err
		}
		return result, nil
	}

	installCtx, cancel := installContext(ctx, spec.InstallTimeout)
	defer cancel()

	var installOutput string
	var err error
	switch spec.InstallMode {
	case provisioning.InstallWithNPM, provisioning.InstallWithImageRepair:
		// Image repair is a container fallback for old images without npm. The
		// host step runs after Node convergence, so both npm-backed modes use
		// the provider's canonical package directly here.
		if strings.TrimSpace(spec.PackageName) == "" {
			return Result{}, errors.New("npm install policy has no package")
		}
		installOutput, err = i.runtime.InstallNPM(installCtx, i.managedPrefix, spec.NPMPackage())
	case provisioning.InstallWithScript:
		if strings.TrimSpace(spec.InstallScript) == "" {
			return Result{}, errors.New("script install policy has no script")
		}
		installOutput, err = i.runtime.InstallScript(installCtx, spec.InstallScript, managedExecutable)
	default:
		return Result{}, fmt.Errorf("unsupported install mode %q", spec.InstallMode)
	}
	if err != nil {
		return Result{}, fmt.Errorf("install %s: %w; output: %s", installLabel(spec), err, output.TruncateTail(installOutput, 1000))
	}

	result.Changed = true
	// Installation and verification have independent budgets. A successful
	// install that used most of its deadline still receives a complete bounded
	// version probe instead of inheriting an almost-expired install context.
	ready, result.DetectedVersion = i.ready(ctx, spec, managedExecutable)
	if spec.VerifyAfterInstall && !ready {
		return Result{}, fmt.Errorf(
			"install %s completed but the managed executable %q has the wrong or unavailable version (detected %q, want %q)",
			installLabel(spec),
			managedExecutable,
			result.DetectedVersion,
			spec.Version,
		)
	}
	if err := i.requireManagedResolution(spec.Binary, managedExecutable); err != nil {
		return Result{}, err
	}
	return result, nil
}

// ready reports whether the managed executable is usable, and the version it
// detected. Without a version check it only tests that the file exists;
// otherwise it runs the version command, bounded by the version timeout, and
// compares its output with the pinned version. A failed probe gives false, "".
func (i *Installer) ready(ctx context.Context, spec provisioning.CLISpec, managedExecutable string) (bool, string) {
	if !spec.CheckVersion {
		return i.runtime.CommandExists(managedExecutable), ""
	}
	versionCtx, cancel := context.WithTimeout(ctx, i.versionTimeout)
	defer cancel()
	versionOutput, err := i.runtime.Version(versionCtx, managedExecutable, spec.VersionArgs...)
	if err != nil {
		return false, ""
	}
	return matchSemanticVersion(versionOutput, spec.Version)
}

// requireManagedResolution returns an error unless looking up binary on PATH
// finds exactly managedExecutable, so runs use the CLI that was installed.
func (i *Installer) requireManagedResolution(binary, managedExecutable string) error {
	resolvedExecutable := i.runtime.ExecutablePath(binary)
	if filepath.Clean(resolvedExecutable) == filepath.Clean(managedExecutable) {
		return nil
	}
	if resolvedExecutable == "" {
		resolvedExecutable = "not found"
	}
	return fmt.Errorf(
		"managed executable %q is installed but PATH resolves %q to %q",
		managedExecutable,
		binary,
		resolvedExecutable,
	)
}

// installContext returns a child of parent that times out after
// timeoutDuration, or after defaultInstallTimeout when that is not positive.
func installContext(parent context.Context, timeoutDuration time.Duration) (context.Context, context.CancelFunc) {
	if timeoutDuration <= 0 {
		timeoutDuration = defaultInstallTimeout
	}
	return context.WithTimeout(parent, timeoutDuration)
}

// matchSemanticVersion scans versionOutput for semantic versions (x.y.z with an
// optional pre-release suffix and leading v). It returns true and the version
// when one equals want exactly; otherwise false and the last version found, or
// "" if none.
func matchSemanticVersion(versionOutput, want string) (bool, string) {
	matches := semanticVersionPattern.FindAllStringSubmatch(versionOutput, -1)
	detected := ""
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		detected = match[1]
		if detected == want {
			return true, detected
		}
	}
	return false, detected
}

// installLabel names the CLI in install error messages: its name, followed by
// the pinned version when the spec asks to report it.
func installLabel(spec provisioning.CLISpec) string {
	if spec.ReportVersion && spec.Version != "" {
		return spec.Name + " " + spec.Version
	}
	return spec.Name
}
