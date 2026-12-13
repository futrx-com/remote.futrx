// Package cli coordinates agent CLI readiness, installation, and repair
// without depending on LXD command details.
package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/output"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/profiles"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Runtime translates CLI queries and mutations into container operations.
type Runtime interface {
	Available() bool
	Version(ctx context.Context, containerName, binary string, arguments ...string) (string, error)
	CommandExists(ctx context.Context, containerName, command string) bool
	InstallRunning(ctx context.Context, containerName, packageName string) bool
	InstallNPM(ctx context.Context, containerName, npmPackage string) (string, error)
	Repair(ctx context.Context, containerName, script string) (string, error)
}

// Provisioner owns agent CLI readiness policy, installation sequencing, and
// coalescing around installs already running inside a container.
type Provisioner struct {
	runtime      Runtime
	profiles     profiles.Source
	repairRecipe func([]harnessprovisioning.Profile) (string, error)
	installWait  time.Duration
	pollInterval time.Duration
}

// Timing sets how a Provisioner waits for a CLI to answer: InstallWait bounds
// the wait after an install, and PollInterval is how often it asks.
type Timing struct {
	InstallWait  time.Duration
	PollInterval time.Duration
}

// NewProvisioner returns a Provisioner that installs and checks CLIs through
// runtime and builds repair scripts by passing profileSource's profiles to
// repairRecipe.
func NewProvisioner(
	runtime Runtime,
	profileSource profiles.Source,
	repairRecipe func([]harnessprovisioning.Profile) (string, error),
) *Provisioner {
	return &Provisioner{
		runtime:      runtime,
		profiles:     profileSource,
		repairRecipe: repairRecipe,
		installWait:  failedInstallWaitTimeout,
		pollInterval: readyPollInterval,
	}
}

// WithTiming replaces p's waits with t and returns p. NewProvisioner's
// defaults suit production; tests use this to run without waiting.
func (p *Provisioner) WithTiming(t Timing) *Provisioner {
	p.installWait = t.InstallWait
	p.pollInterval = t.PollInterval
	return p
}

// Ensure is cheap on the normal path. Missing or stale CLIs are upgraded to
// the repository pin, while concurrent prompt starts wait for an install that
// is already running before starting another one.
func (p *Provisioner) Ensure(ctx context.Context, containerName string, spec harnessprovisioning.CLISpec) error {
	if !p.runtime.Available() {
		return errors.New("lxc not available")
	}
	if p.ready(ctx, containerName, spec) {
		return nil
	}
	if spec.PackageName != "" && p.runtime.InstallRunning(ctx, containerName, spec.PackageName) {
		waitCtx, cancel := context.WithTimeout(ctx, spec.WaitTimeout)
		defer cancel()
		if err := p.waitUntilReady(waitCtx, containerName, spec); err == nil {
			return nil
		}
	}

	installCtx, cancel := context.WithTimeout(ctx, spec.InstallTimeout)
	defer cancel()

	var out string
	var err error
	if spec.InstallMode == harnessprovisioning.InstallWithScript {
		if spec.InstallScript == "" {
			return fmt.Errorf("agent CLI %s uses script install but has no install script", spec.Name)
		}
		out, err = p.runtime.Repair(installCtx, containerName, spec.InstallScript)
	} else if spec.InstallMode == harnessprovisioning.InstallWithImageRepair {
		installScript, scriptErr := p.repairRecipe(p.profiles.Snapshot())
		if scriptErr != nil {
			return fmt.Errorf("prepare agent CLI repair: %w", scriptErr)
		}
		out, err = p.runtime.Repair(installCtx, containerName, installScript)
	} else if p.runtime.CommandExists(installCtx, containerName, "npm") {
		out, err = p.runtime.InstallNPM(installCtx, containerName, spec.NPMPackage())
	} else {
		// Very old containers may pre-date Node/npm. Reuse the full image recipe
		// in that case so the runtime still self-heals from a bare rootfs.
		installScript, scriptErr := p.repairRecipe(p.profiles.Snapshot())
		if scriptErr != nil {
			return fmt.Errorf("prepare agent CLI repair: %w", scriptErr)
		}
		out, err = p.runtime.Repair(installCtx, containerName, installScript)
	}
	if err != nil {
		if waitErr := p.waitAfterInstall(ctx, containerName, spec); waitErr == nil {
			return nil
		}
		return fmt.Errorf("install %s in %s: %w; output: %s",
			cliInstallLabel(spec), containerName, err, output.TruncateTail(out, 1000))
	}
	if spec.VerifyAfterInstall {
		if err := p.waitAfterInstall(ctx, containerName, spec); err != nil {
			return fmt.Errorf("install %s in %s completed but the required version is unavailable: %w",
				cliInstallLabel(spec), containerName, err)
		}
	}
	return nil
}

// cliInstallLabel names the CLI in install errors, with its version only when
// spec asks for the version to be reported.
func cliInstallLabel(spec harnessprovisioning.CLISpec) string {
	if spec.ReportVersion && spec.Version != "" {
		return spec.Name + " " + spec.Version
	}
	return spec.Name
}

// ready reports whether spec's CLI is usable in the container: present when
// its version is not checked, and otherwise answering with at least
// spec.Version.
func (p *Provisioner) ready(ctx context.Context, containerName string, spec harnessprovisioning.CLISpec) bool {
	if !spec.CheckVersion {
		return p.runtime.CommandExists(ctx, containerName, spec.Binary)
	}
	out, err := p.runtime.Version(ctx, containerName, spec.Binary, spec.VersionArgs...)
	return err == nil && semanticVersionAtLeast(out, spec.Version)
}

// waitAfterInstall waits, for up to installWait, until the CLI answers with
// the required version.
func (p *Provisioner) waitAfterInstall(ctx context.Context, containerName string, spec harnessprovisioning.CLISpec) error {
	waitCtx, cancel := context.WithTimeout(ctx, p.installWait)
	defer cancel()
	return p.waitUntilReady(waitCtx, containerName, spec)
}

// waitUntilReady checks the CLI every pollInterval until it is ready, or
// returns ctx's error once ctx ends.
func (p *Provisioner) waitUntilReady(ctx context.Context, containerName string, spec harnessprovisioning.CLISpec) error {
	ticker := time.NewTicker(p.pollInterval)
	defer ticker.Stop()
	for {
		if p.ready(ctx, containerName, spec) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
