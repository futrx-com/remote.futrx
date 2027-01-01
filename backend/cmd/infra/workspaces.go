package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/gotool"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/installation"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/updatestatus"
)

// workspaceUpgrade converges every project container to the current base
// image: it rebakes the image, then hands replacement to the Go lifecycle in
// cmd/upgrade-workspaces, which migrates agent homes, replaces each
// container, reattaches durable mounts and validates the result.
//
// Workspace files survive (they are bind-mounted from the host); anything
// installed in a container's root filesystem outside /workspace is lost, and
// an executable /workspace/setup.sh is replayed after replacement. Containers
// with a running agent are skipped unless includeBusy is set, as an
// infrastructure update does. The control
// plane stays online in maintenance mode, rejecting new prompts until
// replacement completes.
type workspaceUpgrade struct {
	// runner runs go and lxc.
	runner host.Runner
	// console prints progress.
	console host.Console
	// checkout is the selected checkout whose commands run.
	checkout string
	// dataDir is the installation's data directory.
	dataDir string
	// maintenance is the marker the backend checks before accepting prompts.
	maintenance updatestatus.Maintenance
	// progressFile receives structured workspace progress; empty disables it.
	progressFile string
	// selectedRef is the ref the update selected, if any.
	selectedRef string
	// unitPaths are the backend's unit files, canonical first, read for the
	// public address installed FutrX apps are served under.
	unitPaths []string
	// dryRun shows the plan without changing anything.
	dryRun bool
	// rebake rebuilds the base image first.
	rebake bool
	// outdatedOnly keeps containers launched from the current image recipe.
	outdatedOnly bool
	// includeBusy also replaces containers with an active agent.
	includeBusy bool
	// targetVersion runs versioned migrations through this release.
	targetVersion string
}

// workspacesUsage is the upgrade-workspaces help text.
const workspacesUsage = `Usage: sudo /opt/remote.futrx/backend/remote-infra upgrade-workspaces [flags]

Rebakes futrx-remote-dev-base and replaces every eligible project container
with one launched from it. Workspace files survive; anything installed in a
container's root filesystem outside /workspace is lost, and an executable
/workspace/setup.sh is replayed afterwards. An infrastructure update does this
itself, but only for an image and containers whose recipe changed.

Flags:
  --dry-run                show what would happen, change nothing
  --no-rebake              skip the rebake, only recycle containers
  --include-busy           also replace containers with an active agent process
  --target-version=X.Y.Z   run migrations through this release on an untagged
                           QA checkout; tagged updates use their selected release
  --checkout=DIR           checkout to run from (default: FUTRX_INSTALL_DIR)
`

// runUpgradeWorkspaces is the upgrade-workspaces subcommand.
func runUpgradeWorkspaces(ctx context.Context, args []string) error {
	if helpRequested(args) {
		fmt.Print(workspacesUsage)
		return nil
	}
	console := host.Stdio()
	parsed, err := parseArguments(args, argumentSpec{
		values: []string{"target-version", "checkout"},
		flags:  []string{"dry-run", "no-rebake", "include-busy"},
	}, 1)
	if err != nil {
		return err
	}
	if len(parsed.positional) > 0 {
		console.Error("unknown flag: %s", parsed.positional[0])
		return exitStatus(1)
	}
	checkout := envOr(defaultInstallDir, "FUTRX_INSTALL_DIR")
	if dir, ok := parsed.values["checkout"]; ok {
		checkout = dir
	}
	upgrade := newWorkspaceUpgrade(host.Exec{}, console, checkout, envOr(filepath.Join(defaultInstallDir, "data"), "FUTRX_DATA_DIR"))
	upgrade.selectedRef = os.Getenv("FUTRX_CHECKOUT_REF")
	upgrade.dryRun = parsed.flags["dry-run"]
	upgrade.rebake = !parsed.flags["no-rebake"]
	upgrade.includeBusy = parsed.flags["include-busy"]
	if target, ok := parsed.values["target-version"]; ok {
		if !release.Numeric(target) {
			console.Error("expected a numeric release in --target-version")
			return exitStatus(1)
		}
		upgrade.targetVersion = strings.TrimPrefix(target, "v")
	}
	if err := requireRoot("upgrade-workspaces"); err != nil {
		return err
	}
	return upgrade.Run(ctx)
}

// newWorkspaceUpgrade returns an upgrade that rebakes the image and replaces
// every idle container of the checkout's installation, publishing progress
// to the launcher's progress file and holding the maintenance marker in
// dataDir (FUTRX_MAINTENANCE_FILE overrides it).
func newWorkspaceUpgrade(r host.Runner, console host.Console, checkout, dataDir string) workspaceUpgrade {
	return workspaceUpgrade{
		runner:       r,
		console:      console,
		checkout:     checkout,
		dataDir:      dataDir,
		maintenance:  updatestatus.Maintenance{Path: envOr(filepath.Join(dataDir, "self-update", "maintenance.json"), "FUTRX_MAINTENANCE_FILE")},
		progressFile: os.Getenv(updatestatus.ProgressPathVariable),
		rebake:       true,
		unitPaths: []string{
			filepath.Join(systemdUnitDir, defaultServiceName),
			filepath.Join(systemdUnitDir, legacyServiceName),
		},
	}
}

// Run rebakes the base image and replaces project containers. SSH and other
// non-login shells can omit /snap/bin, where Ubuntu installs LXD, so it is
// put on PATH first for the lxc lookup and every command the upgrade runs.
func (u workspaceUpgrade) Run(ctx context.Context) error {
	if err := os.Setenv("PATH", withSnapBin(os.Getenv("PATH"))); err != nil {
		return err
	}
	if _, err := u.runner.LookPath("lxc"); err != nil {
		u.console.Error("lxc CLI not found")
		return exitStatus(1)
	}
	if err := u.selectMigrationTarget(ctx); err != nil {
		return err
	}
	if err := u.rebakeBaseImage(ctx); err != nil {
		return err
	}
	return u.replaceContainers(ctx)
}

// selectMigrationTarget picks the release whose versioned workspace
// migrations run. An update passes the selected ref, and a numeric tag wins
// even when several tags identify the commit; a manual run uses an exact tag
// on HEAD. An untagged checkout skips versioned migrations unless
// --target-version names one.
func (u *workspaceUpgrade) selectMigrationTarget(ctx context.Context) error {
	selected := u.selectedRef
	if !release.Numeric(selected) {
		selected = ""
	}
	version, err := release.Checkout{Repo: git.Open(u.runner, u.checkout)}.BuildVersion(ctx, selected)
	if err != nil {
		u.console.Error("cannot determine migration release from the selected checkout")
		return exitStatus(1)
	}
	if version == "dev" {
		if u.targetVersion == "" {
			u.console.Step("Untagged checkout: skipping versioned workspace migrations (use --target-version to test a release)")
		}
		return nil
	}
	version = strings.TrimPrefix(version, "v")
	if u.targetVersion != "" && u.targetVersion != version {
		u.console.Error("migration target %s conflicts with checkout release %s", u.targetVersion, version)
		return exitStatus(1)
	}
	u.targetVersion = version
	return nil
}

// rebakeBaseImage rebuilds the base image unless --no-rebake was given.
func (u workspaceUpgrade) rebakeBaseImage(ctx context.Context) error {
	if !u.rebake {
		u.console.Step("Skipping rebake (--no-rebake) — recycling containers onto the existing image")
		return nil
	}
	if u.dryRun {
		u.console.Step("[dry-run] would rebake base image (go run ./cmd/build-base-image -overwrite)")
		return nil
	}
	u.console.Step("Rebaking base image (60-120s)")
	if err := u.module().Run(ctx, "./cmd/build-base-image", []string{"-overwrite"}); err != nil {
		return err
	}
	u.console.OK("base image rebaked")
	return nil
}

// replaceContainers runs cmd/upgrade-workspaces with the maintenance marker
// held, so the backend rejects new prompts while containers are replaced but
// keeps serving update progress.
func (u workspaceUpgrade) replaceContainers(ctx context.Context) error {
	u.console.Step("Migrating and replacing project containers")
	var args []string
	if u.dryRun {
		args = append(args, "--dry-run")
	}
	if u.outdatedOnly {
		args = append(args, "--outdated-only")
	}
	if u.includeBusy {
		args = append(args, "--include-busy")
	}
	if u.progressFile != "" {
		args = append(args, "--progress-file", u.progressFile)
	}
	if !u.dryRun {
		if err := u.maintenance.Hold(os.Getpid(), time.Now()); err != nil {
			return err
		}
		defer u.maintenance.Release()
	}
	if u.targetVersion != "" && !u.dryRun {
		buildDir, err := os.MkdirTemp("", "remote-migrate-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(buildDir)
		migrate := filepath.Join(buildDir, "migrate")
		if err := u.module().Build(ctx, "./cmd/migrate", migrate, gotool.BuildOptions{}); err != nil {
			return err
		}
		args = append(args, "--", migrate, "--target-version="+u.targetVersion)
	}
	env := []string{"DATA_DIR=" + u.dataDir}
	if hostname, ok := installation.HostnameFromUnits(u.unitPaths...); ok {
		env = append(env, "BASE_URL=https://"+hostname)
	}
	if err := u.module().Run(ctx, "./cmd/upgrade-workspaces", args, env...); err != nil {
		return err
	}
	u.console.OK("workspace lifecycle convergence complete")
	return nil
}

// module is the checkout's Go module.
func (u workspaceUpgrade) module() gotool.Module {
	return gotool.NewModule(u.runner, filepath.Join(u.checkout, "backend"))
}

// withSnapBin returns path with snapBin appended unless it is already listed.
func withSnapBin(path string) string {
	if path == "" {
		return snapBin
	}
	if contains(filepath.SplitList(path), snapBin) {
		return path
	}
	return path + string(filepath.ListSeparator) + snapBin
}
