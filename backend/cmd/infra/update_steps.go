package main

import (
	"context"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// hostUpdateSteps runs an update's convergence steps on this host, in this
// process: the installer, the workspace upgrade and the application deployer
// that install, upgrade-workspaces and deploy-app run on their own.
type hostUpdateSteps struct {
	// runner runs host commands.
	runner host.Runner
	// console prints progress.
	console host.Console
	// installDir is the installed checkout.
	installDir string
}

// Install converges the host like remote-infra install.
func (s hostUpdateSteps) Install(ctx context.Context, options installOptions) error {
	return newInstaller(s.runner, s.console, options, "/").Run(ctx)
}

// UpgradeWorkspaces recycles project containers launched from an older base
// image recipe, stopping any agent running in them, and runs the selected
// release's versioned migrations in all.
func (s hostUpdateSteps) UpgradeWorkspaces(ctx context.Context, selectedRef string) error {
	upgrade := newWorkspaceUpgrade(s.runner, s.console, s.installDir, envOr(filepath.Join(s.installDir, "data"), "FUTRX_DATA_DIR"))
	upgrade.selectedRef = selectedRef
	upgrade.rebake = false
	upgrade.outdatedOnly = true
	upgrade.includeBusy = true
	return upgrade.Run(ctx)
}

// DeployApplication deploys the release tag ref application-only.
func (s hostUpdateSteps) DeployApplication(ctx context.Context, ref string) error {
	return newDeployer(s.runner, s.console, s.installDir).Run(ctx, ref)
}
