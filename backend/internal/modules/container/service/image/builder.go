// Package image owns the recipe and workflow for publishing the development
// image consumed by project containers.
package image

// Base-image provisioning. The same install script is used in two places:
//   1. As the recipe baked into the published futrx-remote-dev-base image.
//   2. As the fallback when an already-running container predates Node/npm.
//
// Agent packages supply CLI definitions through provisioning profiles, so
// image builds and runtime repair use the same tested pins as prompt startup.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/output"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Runtime translates the image workflow's semantic operations to a container
// runtime. Command arguments and transport details remain behind this port.
type Runtime interface {
	Available() bool
	DeleteContainer(ctx context.Context, containerName string) (string, error)
	LaunchContainer(ctx context.Context, sourceImage, containerName string) (string, error)
	ExecuteScript(ctx context.Context, containerName, script string) (string, error)
	StopContainer(ctx context.Context, containerName string) (string, error)
	PublishImage(ctx context.Context, containerName, alias, description, fingerprint string) (string, error)
}

// ProfileSource supplies immutable snapshots for recipe generation.
type ProfileSource interface {
	Snapshot() []harnessprovisioning.Profile
}

// buildStageResult carries a build stage's output and error from the
// goroutine that runs it back to runBuildStage.
type buildStageResult struct {
	output string
	err    error
}

// Builder owns the disposable builder lifecycle and publishes the
// profile-derived development image consumed by project containers.
type Builder struct {
	runtime        Runtime
	profiles       ProfileSource
	networkWarmup  time.Duration
	networkTimeout time.Duration
	networkPoll    time.Duration
	progress       ProgressReporter
}

// Timing sets how a Builder waits for a freshly launched builder container's
// network: NetworkWarmup before the first IPv4 egress probe, NetworkPoll
// between probes, and NetworkTimeout before it gives up on egress.
type Timing struct {
	NetworkWarmup  time.Duration
	NetworkTimeout time.Duration
	NetworkPoll    time.Duration
}

// runBuildStage runs one numbered build stage, reporting when it starts,
// every baseImageProgressTick while it runs, and whether it succeeded or
// failed, and returns the stage's output and error.
func (b *Builder) runBuildStage(stage int, description string, run func() (string, error)) (string, error) {
	started := time.Now()
	b.reportProgress(Progress{
		Stage:       stage,
		StageCount:  baseImageBuildStageCount,
		Description: description,
		State:       ProgressStarted,
	})

	done := make(chan buildStageResult, 1)
	go func() {
		out, err := run()
		done <- buildStageResult{output: out, err: err}
	}()

	ticker := time.NewTicker(baseImageProgressTick)
	defer ticker.Stop()
	for {
		select {
		case result := <-done:
			elapsed := time.Since(started).Round(time.Second)
			if result.err != nil {
				b.reportProgress(Progress{
					Stage:       stage,
					StageCount:  baseImageBuildStageCount,
					Description: description,
					State:       ProgressFailed,
					Elapsed:     elapsed,
				})
			} else {
				b.reportProgress(Progress{
					Stage:       stage,
					StageCount:  baseImageBuildStageCount,
					Description: description,
					State:       ProgressSucceeded,
					Elapsed:     elapsed,
				})
			}
			return result.output, result.err
		case <-ticker.C:
			elapsed := time.Since(started).Round(time.Second)
			b.reportProgress(Progress{
				Stage:       stage,
				StageCount:  baseImageBuildStageCount,
				Description: description,
				State:       ProgressRunning,
				Elapsed:     elapsed,
			})
		}
	}
}

// reportProgress passes progress to the builder's reporter, if it has one.
func (b *Builder) reportProgress(progress Progress) {
	if b.progress != nil {
		b.progress.ReportImageBuildProgress(progress)
	}
}

// NewBuilder returns an image builder for the provider-neutral development
// image.
func NewBuilder(
	runtime Runtime,
	profileSource ProfileSource,
	progress ProgressReporter,
) *Builder {
	return &Builder{
		runtime:        runtime,
		profiles:       profileSource,
		networkWarmup:  baseImageNetworkWarmup,
		networkTimeout: baseImageNetworkTimeout,
		networkPoll:    baseImageNetworkPoll,
		progress:       progress,
	}
}

// WithTiming replaces b's network waits with t, zero durations included, and
// returns b. NewBuilder's defaults suit production; tests use this to run
// without waiting.
func (b *Builder) WithTiming(t Timing) *Builder {
	b.networkWarmup = t.NetworkWarmup
	b.networkTimeout = t.NetworkTimeout
	b.networkPoll = t.NetworkPoll
	return b
}

// Build launches a fresh SourceImage container, runs the install script,
// publishes the result under alias, and removes the builder. If alias is
// empty, Alias is used.
//
// Any previous publish at alias is NOT removed automatically. Callers that
// want a clean overwrite must delete the image first.
func (b *Builder) Build(ctx context.Context, alias string) error {
	if !b.runtime.Available() {
		return errors.New("lxc CLI not found on PATH - install LXD on the host first")
	}
	if alias == "" {
		alias = Alias
	}
	profiles := b.profiles.Snapshot()
	installScript, err := InstallScript(profiles)
	if err != nil {
		return err
	}

	// Clean up any leftover builder from a previous interrupted run before
	// trying to launch a fresh one. Failures are deliberately tolerated.
	cleanCtx, cleanCancel := context.WithTimeout(ctx, deleteTimeout)
	_, _ = b.runtime.DeleteContainer(cleanCtx, baseImageBuilderName)
	cleanCancel()

	bctx, bcancel := context.WithTimeout(ctx, baseImageBuildTimeout)
	defer bcancel()

	// Cleanup deliberately outlives a canceled caller so interrupted builds do
	// not strand their disposable container.
	defer func() {
		dctx, dcancel := context.WithTimeout(context.Background(), deleteTimeout)
		defer dcancel()
		_, _ = b.runtime.DeleteContainer(dctx, baseImageBuilderName)
	}()

	out, err := b.runBuildStage(1, "Downloading Ubuntu 24.04 and starting the builder", func() (string, error) {
		return b.runtime.LaunchContainer(bctx, SourceImage, baseImageBuilderName)
	})
	if err != nil {
		return fmt.Errorf("launch builder: %w; output: %s", err, out)
	}

	// Give cloud-init / systemd-resolved a moment so apt-get can reach the
	// network on the first try.
	select {
	case <-time.After(b.networkWarmup):
	case <-bctx.Done():
		return bctx.Err()
	}

	// Block until the builder has IPv4 egress, rather than failing the build
	// on a container that is merely still booting (see waitForIPv4Egress).
	if err := b.waitForIPv4Egress(bctx); err != nil {
		return err
	}

	out, err = b.runBuildStage(2, "Installing system tools, Node.js, and agent CLIs", func() (string, error) {
		return b.runtime.ExecuteScript(bctx, baseImageBuilderName, installScript)
	})
	if err != nil {
		return fmt.Errorf("install script: %w; output: %s", err, output.TruncateTail(out, 2000))
	}

	out, err = b.runBuildStage(3, "Finalizing the builder container", func() (string, error) {
		return b.runtime.StopContainer(bctx, baseImageBuilderName)
	})
	if err != nil {
		return fmt.Errorf("stop builder: %w; output: %s", err, out)
	}

	pctx, pcancel := context.WithTimeout(ctx, baseImagePublishTimeout)
	defer pcancel()
	out, err = b.runBuildStage(4, "Publishing the reusable workspace image", func() (string, error) {
		return b.runtime.PublishImage(
			pctx,
			baseImageBuilderName,
			alias,
			description(profiles),
			Fingerprint(),
		)
	})
	if err != nil {
		return fmt.Errorf("publish: %w; output: %s", err, out)
	}

	return nil
}

// waitForIPv4Egress blocks until the builder container can open an outbound
// IPv4 connection, or until networkTimeout has passed without one.
//
// It is a pre-flight for the one network failure that is invisible until it
// is expensive. When a container cannot reach IPv4, the build still gets a
// long way: Docker and most host firewalls leave ip6tables untouched, so a
// stranded container reaches everything that publishes an AAAA record — apt,
// NodeSource, the npm registry and Google's CDN all succeed, and the build
// only dies on the first IPv4-only host it needs, four stages and several
// minutes in, reported as a bare connection timeout with no hint at the cause.
// Probing before any stage runs turns that into an immediate, actionable
// error.
//
// The probe is deliberately patient. A container that has not yet finished
// DHCP on the bridge has no IPv4 route at all, so connect() fails immediately
// with ENETUNREACH — indistinguishable from a blocked path except in timing,
// and far more common. That is a booting container, not a broken host.
// Probing once after a fixed warmup therefore fails healthy hosts whenever the
// lease takes longer than the warmup, which it does on a loaded or small
// machine. Polling costs a healthy build only the time the lease actually
// needs, and the build has a 15-minute budget to spend.
func (b *Builder) waitForIPv4Egress(ctx context.Context) error {
	deadline := time.Now().Add(b.networkTimeout)
	for attempts := 1; ; attempts++ {
		_, err := b.runtime.ExecuteScript(ctx, baseImageBuilderName, ipv4EgressProbe)
		if err == nil {
			return nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf(ipv4EgressHint, b.networkTimeout, attempts)
		}
		select {
		case <-time.After(b.networkPoll):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
