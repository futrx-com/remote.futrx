package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/health"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/migration"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/updatestatus"
)

// deployer deploys an application-only release: the frontend and backend of a
// release tag in the installed major/minor line. Host dependencies, Caddy,
// systemd units, LXD, the base image and project containers stay unchanged;
// `remote-infra update --kind=infrastructure` converges those.
//
// A failure restores the previous checkout and binary only when the previous
// binary can still read the conversation store. After the SQLite cutover a
// JSONL-only binary would hide newer conversations, so the service is stopped
// for recovery instead.
type deployer struct {
	// runner runs git, systemctl, npm and go.
	runner host.Runner
	// console prints progress.
	console host.Console
	// conversations checks and migrates conversation storage.
	conversations conversationStore
	// health waits for the restarted backend.
	health healthWaiter
	// progress publishes phases for the admin status API.
	progress updatestatus.Progress
	// installDir is the installed checkout.
	installDir string
	// service is the backend's systemd unit.
	service string
	// port is the backend's loopback port.
	port string
}

// conversationStore is the conversation-storage contract a deployment checks
// and migrates. migration.Conversations implements it.
type conversationStore interface {
	// CheckCompatibility refuses a binary that cannot read the existing store.
	CheckCompatibility(ctx context.Context, binary, dataDir string) error
	// Migrate migrates the store with chat paused.
	Migrate(ctx context.Context, binary, dataDir, service, sourceDir, version string) error
	// RollbackSafe reports, as nil, that previous can read what candidate wrote.
	RollbackSafe(ctx context.Context, candidate, previous, dataDir string) error
	// ClearUpgradePage removes the page Caddy serves while the backend restarts.
	ClearUpgradePage() error
}

// healthWaiter waits for an HTTP endpoint. health.Checker implements it.
type healthWaiter interface {
	// Wait polls url until it answers or the deadline passes.
	Wait(ctx context.Context, url string, timeout time.Duration, projectsDir string) error
}

// deployment is the state a deployment needs to finish or roll back.
type deployment struct {
	// targetRef is the release tag being deployed.
	targetRef string
	// targetCommit is the tag's commit.
	targetCommit string
	// previousSHA is the checkout's commit before the deployment.
	previousSHA string
	// stageDir holds the staged and previous binaries.
	stageDir string
	// binaryReplaced records that the live binary was overwritten.
	binaryReplaced bool
	// succeeded records that every check passed.
	succeeded bool
}

// deployUsage is the deploy-app help text.
const deployUsage = `remote.futrx — production application-only release deployer.

Deploys frontend/backend code when the installed and target releases have the
same MAJOR.MINOR version (for example, 0.4.1 -> 0.4.2). The in-app updater
selects this automatically for that case. This is an alias of
` + "`remote-infra update --kind=application --ref=<release-tag>`" + `.

The target must resolve as a release tag after fetching tags from the
installed checkout's origin. Major/minor crossings, unknown installed versions
and legacy two-component versions are rejected; use infra/update.sh for those.

Usage:
  sudo /opt/remote.futrx/backend/remote-infra deploy-app --ref=<release-tag>

Environment: FUTRX_INSTALL_DIR, FUTRX_SERVICE_NAME, FUTRX_SERVICE_PORT.
`

// runDeployApp is the deploy-app subcommand, the application kind of update.
func runDeployApp(ctx context.Context, args []string) error {
	if helpRequested(args) {
		fmt.Print(deployUsage)
		return nil
	}
	parsed, err := parseArguments(args, argumentSpec{values: []string{"ref"}}, 2)
	if err != nil {
		return err
	}
	if len(parsed.positional) > 0 {
		fmt.Fprintf(os.Stderr, "unexpected argument: %s\n", parsed.positional[0])
		return exitStatus(2)
	}
	ref := parsed.values["ref"]
	if ref == "" {
		fmt.Fprintln(os.Stderr, "--ref=<release-tag> is required")
		return exitStatus(2)
	}
	return newDeployer(host.Exec{}, host.Stdio(), envOr(defaultInstallDir, "FUTRX_INSTALL_DIR", "INSTALL_DIR")).Run(ctx, ref)
}

// newDeployer returns the deployer for the installation at installDir, with
// the service and port from the environment.
func newDeployer(r host.Runner, console host.Console, installDir string) deployer {
	conversations := migration.NewConversations(r, console)
	conversations.UpgradePageDir = envOr(migration.DefaultUpgradePageDir, "FUTRX_UPGRADE_PAGE_DIR")
	return deployer{
		runner:        r,
		console:       console,
		conversations: conversations,
		health:        health.New(os.Stderr),
		progress:      updatestatus.FromEnvironment(),
		installDir:    installDir,
		service:       envOr(defaultServiceName, "FUTRX_SERVICE_NAME"),
		port:          envOr(defaultServicePort, "FUTRX_SERVICE_PORT", "PORT"),
	}
}

// Run checks the installation, then deploys the release tag ref.
func (d deployer) Run(ctx context.Context, ref string) error {
	if err := d.validate(ctx); err != nil {
		return err
	}
	return d.Deploy(ctx, ref)
}

// Deploy builds and deploys the release tag ref.
func (d deployer) Deploy(ctx context.Context, ref string) (err error) {
	binary := d.binary()
	checkout := d.checkout()
	state := &deployment{targetRef: ref}
	if state.previousSHA, err = checkout.Refs().Head(ctx); err != nil {
		return err
	}
	if err := checkout.Origin().FetchTags(ctx); err != nil {
		return err
	}
	current := release.Checkout{Repo: checkout}.CurrentVersion(ctx)
	commit, err := checkout.Tags().Commit(ctx, ref)
	if err != nil {
		return fmt.Errorf("release tag is unavailable after fetching origin: %s", ref)
	}
	state.targetCommit = commit
	if release.UpdateKind(current, ref) != release.KindApplication {
		if current == "" {
			current = "unknown"
		}
		d.console.Errorf("refusing application-only deployment from %s to %s\n", current, ref)
		d.console.Errorf("major/minor changes require: sudo bash %s/infra/update.sh --ref=%s\n", d.installDir, ref)
		return exitStatus(1)
	}

	if state.stageDir, err = os.MkdirTemp(filepath.Join(d.installDir, "backend"), ".app-deploy."); err != nil {
		return err
	}
	if err := copyPreserving(binary, d.previousBinary(state)); err != nil {
		os.RemoveAll(state.stageDir)
		return err
	}
	defer func() { d.finish(context.WithoutCancel(ctx), state) }()

	d.progress.Write("application-build", "Building the application update")
	d.console.Printf("==> Deploying application release %s (%s)\n", ref, commit)
	d.console.Printf("    infrastructure, base image, and project containers will be unchanged\n")
	if err := checkout.ResetHard(ctx, commit); err != nil {
		return err
	}
	build := builder{runner: d.runner, console: d.console}
	d.console.Printf("==> Building frontend\n")
	if err := build.Frontend(ctx, d.installDir, 0); err != nil {
		return err
	}
	// The selected ref was verified as a release tag above. Stamp that exact
	// tag: git describe can choose a different tag when two releases share
	// one commit.
	d.console.Printf("==> Building backend\n")
	staged := filepath.Join(state.stageDir, "remote")
	if err := build.Backend(ctx, d.installDir, ref, staged); err != nil {
		return err
	}
	dataDir := d.dataDir()
	if err := d.conversations.CheckCompatibility(ctx, staged, dataDir); err != nil {
		return err
	}
	if err := installExecutable(staged, binary); err != nil {
		return err
	}
	state.binaryReplaced = true

	d.progress.Write("conversation-migration", "Migrating conversation storage")
	if err := d.conversations.Migrate(ctx, binary, dataDir, d.service, d.installDir, ref); err != nil {
		return err
	}
	d.progress.Write("application-restart", "Restarting the application")
	if err := d.unit().Restart(ctx); err != nil {
		return err
	}
	url := "http://127.0.0.1:" + d.port + "/"
	if err := d.health.Wait(ctx, url, healthTimeout, filepath.Join(dataDir, "projects")); err != nil {
		return err
	}
	if err := d.conversations.ClearUpgradePage(); err != nil {
		return err
	}
	if !d.unit().IsActive(ctx) {
		return fmt.Errorf("%s is not active after the restart", d.service)
	}
	d.progress.Write("finishing", "Verifying the application update")
	deployed, err := checkout.Refs().Head(ctx)
	if err != nil {
		return err
	}
	if deployed != commit {
		return fmt.Errorf("deployed %s, expected %s", deployed, commit)
	}
	state.succeeded = true
	d.console.Printf("\n✓ application release %s deployed\n", ref)
	return nil
}

// validate checks the installation before anything changes. The
// missing-checkout check runs first so a wrong path reports that instead of a
// root demand.
func (d deployer) validate(ctx context.Context) error {
	if state, err := d.checkout().Inspect(); err != nil || state != git.Checkout {
		return fmt.Errorf("%s is not an installed git checkout; run infra/install.sh first", d.installDir)
	}
	if err := requireRoot("this application deployer"); err != nil {
		return err
	}
	if !d.unit().Exists(ctx) {
		return fmt.Errorf("%s is not installed; run infra/install.sh first", d.service)
	}
	if info, err := os.Stat(d.binary()); err != nil || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("installed application binary is missing or not executable: %s", d.binary())
	}
	for _, name := range []string{"git", "npm", "go", "systemctl"} {
		if _, err := d.runner.LookPath(name); err != nil {
			return fmt.Errorf("missing required command: %s\nrun infra/update.sh to converge host dependencies", name)
		}
	}
	return nil
}

// finish rolls a failed deployment back when that is storage-safe and always
// removes the staged binaries. It runs even after cancellation.
func (d deployer) finish(ctx context.Context, state *deployment) {
	if !state.succeeded {
		d.rollback(ctx, state)
	}
	os.Remove(d.previousBinary(state))
	os.Remove(filepath.Join(state.stageDir, "remote"))
	os.Remove(state.stageDir)
}

// rollback restores the previous release, or stops the service when the
// previous binary could not read the current conversation store.
func (d deployer) rollback(ctx context.Context, state *deployment) {
	dataDir := d.dataDir()
	if host.Exists(filepath.Join(dataDir, "conversation-migration")) {
		d.console.Errorf("Chat remains paused for migration recovery; see the update log.\n")
		return
	}
	if err := d.conversations.RollbackSafe(ctx, d.binary(), d.previousBinary(state), dataDir); err != nil {
		d.console.Errorf("%v\n", err)
		_ = d.unit().Stop(ctx)
		return
	}
	d.console.Errorf("Application deployment failed; restoring the previous release\n")
	_ = d.checkout().ResetHard(ctx, state.previousSHA)
	if !state.binaryReplaced {
		return
	}
	if err := installExecutable(d.previousBinary(state), d.binary()); err != nil {
		d.console.Errorf("%v\n", err)
	}
	_ = d.unit().Restart(ctx)
}

// unit is the backend's systemd unit.
func (d deployer) unit() systemd.Unit {
	return systemd.NewUnit(d.runner, d.service)
}

// checkout is the installed git checkout.
func (d deployer) checkout() git.Repository {
	return git.Open(d.runner, d.installDir)
}

// binary is the installed backend binary.
func (d deployer) binary() string {
	return filepath.Join(d.installDir, "backend", "remote")
}

// dataDir is the installation's data directory.
func (d deployer) dataDir() string {
	return filepath.Join(d.installDir, "data")
}

// previousBinary is the copy of the binary taken before deploying.
func (d deployer) previousBinary(state *deployment) string {
	return filepath.Join(state.stageDir, "previous")
}
