package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/installation"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/updatestatus"
)

// updater updates an installed host to a release. An application update
// deploys the frontend and backend only (deployer); an infrastructure update
// selects the release, hands over to its remote-infra when that moves the
// checkout, then converges the host in-process like install and recycles
// workspaces onto the rebuilt base image. The progress phases and messages
// are what the Settings -> Updates page shows.
type updater struct {
	// console prints progress.
	console host.Console
	// options are the parsed update options.
	options updateOptions
	// installDir is the installed checkout.
	installDir string
	// legacyDir is the installation's directory before the rename.
	legacyDir string
	// unitPaths are the backend's unit files, canonical first, read for the
	// hostname.
	unitPaths []string
	// servicePort is the backend's loopback port.
	servicePort string
	// checkout reads and selects the installed release.
	checkout release.Checkout
	// selector selects the release and hands over when it moves the checkout.
	selector releaseSelector
	// steps run the convergence.
	steps updateSteps
	// progress publishes phases for the admin status API.
	progress updatestatus.Progress
	// environment is the host the update converges.
	environment hostEnvironment
}

// updateOptions are the update flags. infra/update.sh, the backend's
// launcher and an older release's hand-off pass them.
type updateOptions struct {
	// hostname is the public hostname; empty reads it from the installed unit.
	hostname string
	// ref is the release tag (or QA ref) to update to; empty is the latest
	// release.
	ref string
	// kind is release.KindApplication or release.KindInfrastructure; empty
	// classifies the update from the installed and target versions.
	kind string
	// includeBusy is only passed on to older releases, which skip workspaces
	// with an active agent process without it. This release always stops them.
	includeBusy bool
	// skipWorkspaces keeps the existing base image and project containers.
	skipWorkspaces bool
	// selected means the checkout is already at ref.
	selected bool
}

// releaseSelector selects the release to converge, handing over to it when
// that moves the checkout. handoff implements it.
type releaseSelector interface {
	// SelectRelease selects requested (or the latest release) and returns
	// only when this process should converge it.
	SelectRelease(ctx context.Context, requested string, command selectedCommand) (release.Selection, error)
}

// updateSteps are the convergence steps an update runs. hostUpdateSteps
// runs them on the host; tests record them.
type updateSteps interface {
	// Install converges the host like remote-infra install.
	Install(ctx context.Context, options installOptions) error
	// UpgradeWorkspaces recycles project containers onto the current image,
	// stopping any agent running in them.
	UpgradeWorkspaces(ctx context.Context, selectedRef string) error
	// DeployApplication deploys an application-only release.
	DeployApplication(ctx context.Context, ref string) error
}

// updateUsage is the update help text.
const updateUsage = `Usage: remote-infra update [hostname] [flags]

Updates an installed host. The application kind deploys the frontend and
backend of a release in the installed MAJOR.MINOR line. The infrastructure
kind selects the release, hands over to its own remote-infra when that moves
the checkout, converges host dependencies and configuration like install,
and, when the base image recipe changed, rebuilds it and recycles outdated
workspaces onto it. Updating stops any running agent. A release
that predates remote-infra (0.47.0 or earlier) is handed to its own
infra/update.sh instead.

Flags:
  --ref=<ref>        release tag (or QA ref) to update to; default: latest release
  --kind=<kind>      application or infrastructure; default: classified from the
                     installed and target versions
  --include-busy     accepted for older releases; agents are always stopped
  --skip-workspaces  keep the existing base image and project containers
  --selected         the checkout is already at --ref

With no hostname, it is read from the installed systemd unit. infra/update.sh
runs this with --kind=infrastructure. --selected is a cross-release contract:
an older remote-infra execs a newer one with it, so these flags must stay
backward compatible.

Environment: FUTRX_INSTALL_DIR, FUTRX_LEGACY_INSTALL_DIR,
FUTRX_SERVICE_UNIT_PATH, FUTRX_LEGACY_SERVICE_UNIT_PATH,
FUTRX_UPDATE_PROGRESS_PATH. FUTRX_UPDATE_SELECTED_REF, which older updaters
set when they re-executed infra/update.sh, is the ref when --ref is absent.
FUTRX_UPDATE_REEXECED is accepted and ignored: the release is selected again,
which leaves a checkout already at the ref where it is.
`

const (
	// legacySelectedRefVariable carries the selected ref from updaters before
	// the Go updater, which re-executed infra/update.sh with it.
	legacySelectedRefVariable = "FUTRX_UPDATE_SELECTED_REF"
	// legacyReexecVariable marks infra/update.sh before the Go updater as
	// re-executed from its selected checkout.
	legacyReexecVariable = "FUTRX_UPDATE_REEXECED"
)

// runUpdate is the update subcommand.
func runUpdate(ctx context.Context, args []string) error {
	if helpRequested(args) {
		fmt.Print(updateUsage)
		return nil
	}
	options, err := parseUpdateOptions(args)
	if err != nil {
		return err
	}
	options = options.inheritSelectedRef(os.Getenv(legacySelectedRefVariable))
	if err := requireRoot("this updater"); err != nil {
		return err
	}
	return newUpdater(host.Exec{}, host.Stdio(), options).Run(ctx)
}

// parseUpdateOptions reads the update flags and the optional hostname.
func parseUpdateOptions(args []string) (updateOptions, error) {
	parsed, err := parseArguments(args, argumentSpec{
		values: []string{"ref", "kind"},
		flags:  []string{"include-busy", "skip-workspaces", "selected"},
	}, 1)
	if err != nil {
		return updateOptions{}, err
	}
	if len(parsed.positional) > 1 {
		fmt.Fprintf(os.Stderr, "unexpected argument: %s\n", parsed.positional[1])
		return updateOptions{}, exitStatus(1)
	}
	options := updateOptions{
		ref:            parsed.values["ref"],
		kind:           parsed.values["kind"],
		includeBusy:    parsed.flags["include-busy"],
		skipWorkspaces: parsed.flags["skip-workspaces"],
		selected:       parsed.flags["selected"],
	}
	if len(parsed.positional) == 1 {
		if err := checkHostname(parsed.positional[0]); err != nil {
			return updateOptions{}, err
		}
		options.hostname = parsed.positional[0]
	}
	switch options.kind {
	case "", release.KindApplication, release.KindInfrastructure:
	default:
		fmt.Fprintf(os.Stderr, "--kind must be %s or %s\n", release.KindApplication, release.KindInfrastructure)
		return updateOptions{}, exitStatus(2)
	}
	return options, nil
}

// newUpdater returns the updater of this host's installation.
func newUpdater(r host.Runner, console host.Console, options updateOptions) updater {
	installDir := envOr(defaultInstallDir, "FUTRX_INSTALL_DIR")
	return updater{
		console:    console,
		options:    options,
		installDir: installDir,
		legacyDir:  envOr(defaultLegacyInstallDir, "FUTRX_LEGACY_INSTALL_DIR"),
		unitPaths: []string{
			envOr(filepath.Join(systemdUnitDir, defaultServiceName), "FUTRX_SERVICE_UNIT_PATH"),
			envOr(filepath.Join(systemdUnitDir, legacyServiceName), "FUTRX_LEGACY_SERVICE_UNIT_PATH"),
		},
		servicePort: envOr(defaultServicePort, "SERVICE_PORT"),
		checkout:    release.Checkout{Repo: git.Open(r, installDir)},
		selector:    newHandoff(r, console, installDir),
		steps:       hostUpdateSteps{runner: r, console: console, installDir: installDir},
		progress:    updatestatus.FromEnvironment(),
		environment: newHostEnvironment(installDir),
	}
}

// Run migrates a pre-rename installation, then runs the application or
// infrastructure update.
func (u updater) Run(ctx context.Context) error {
	if _, err := installation.NewMigration(u.installDir, u.legacyDir, u.console.Out).Run(); err != nil {
		return err
	}
	if state, err := u.checkout.Repo.Inspect(); err != nil || state != git.Checkout {
		return fmt.Errorf("%s is not an installed git checkout; run infra/install.sh first", u.installDir)
	}
	kind, ref := u.options.kind, u.options.ref
	if kind == "" || (kind == release.KindApplication && ref == "") {
		var err error
		if kind, ref, err = u.classify(ctx); err != nil {
			return err
		}
	}
	if kind == release.KindApplication {
		return u.steps.DeployApplication(ctx, ref)
	}
	return u.converge(ctx, ref)
}

// classify fetches the release tags and returns the kind of update from the
// installed version to the requested (or latest) release, and that release,
// as the in-app updater classifies it. An explicit --kind wins.
func (u updater) classify(ctx context.Context) (string, string, error) {
	if err := u.checkout.Repo.Origin().FetchTags(ctx); err != nil {
		return "", "", err
	}
	target := u.options.ref
	if target == "" {
		latest, ok, err := u.checkout.LatestTag(ctx)
		if err != nil {
			return "", "", err
		}
		if !ok {
			return "", "", u.noRelease()
		}
		target = latest
	}
	kind := u.options.kind
	if kind == "" {
		kind = release.UpdateKind(u.checkout.CurrentVersion(ctx), target)
	}
	return kind, target, nil
}

// converge runs the infrastructure update of infra/update.sh: select the
// release (handing over when it moves the checkout), converge the host, then
// recycle workspaces or finish.
func (u updater) converge(ctx context.Context, ref string) error {
	if !u.options.selected || ref == "" {
		// A legacy hand-off marked the checkout selected without naming a
		// ref; that is not proof an immutable release was selected.
		selection, err := u.selector.SelectRelease(ctx, ref, u.options)
		if errors.Is(err, release.ErrNoRelease) {
			return u.noRelease()
		}
		if err != nil {
			return err
		}
		ref = selection.Ref
	}
	hostname, err := u.hostname()
	if err != nil {
		return err
	}
	osID, err := u.environment.distribution()
	if err != nil {
		return err
	}
	u.environment.apply()
	install := installOptions{
		hostname:         hostname,
		local:            hostname == localHostname,
		installDir:       u.installDir,
		servicePort:      u.servicePort,
		checkoutRef:      ref,
		osID:             osID,
		skipDNSCheck:     true,
		rebuildBaseImage: !u.options.skipWorkspaces,
		selected:         true,
	}

	if u.options.skipWorkspaces {
		u.progress.Write("host-convergence", "Converging the host and application")
		if err := u.steps.Install(ctx, install); err != nil {
			return err
		}
		u.progress.Write("finishing", "Finishing the infrastructure update")
	} else {
		// The convergence rebuilds the base image when its recipe changed,
		// after the new backend is built; the workspace upgrade only recycles
		// containers launched from an older recipe.
		u.progress.Write("host-convergence", "Converging the host and the workspace image")
		if err := u.steps.Install(ctx, install); err != nil {
			return err
		}
		u.progress.Write("workspace-migration", "Preparing workspace migration")
		if err := u.steps.UpgradeWorkspaces(ctx, ref); err != nil {
			return err
		}
	}
	// The workspace summary, including project setup warnings, stays in the
	// progress file for the UI.
	u.console.Printf("\n✓ update complete\n")
	return nil
}

// hostname is the --hostname given, or the one the installer rendered into
// the backend's unit. During a rename migration only the legacy unit may
// exist yet.
func (u updater) hostname() (string, error) {
	hostname, ok := installation.HostnameFromUnits(u.unitPaths...)
	if u.options.hostname != "" {
		if (hostname == localHostname) != (u.options.hostname == localHostname) {
			return "", errors.New("an update cannot switch between local and public installations")
		}
		return u.options.hostname, nil
	}
	if ok {
		return hostname, nil
	}
	u.console.Errorf("could not detect hostname from %s or %s — pass it explicitly:\n", u.unitPaths[0], u.unitPaths[1])
	u.console.Errorf("  sudo bash %s <hostname>\n", filepath.Join(u.installDir, "infra", "update.sh"))
	return "", exitStatus(1)
}

// noRelease reports that origin has no release to update to.
func (u updater) noRelease() error {
	u.console.Errorf("no complete numeric release tag is available for update\n")
	return exitStatus(1)
}

// selectedArgs renders the options for the selected release's remote-infra.
// Only infrastructure updates hand over.
func (o updateOptions) selectedArgs(ref string) []string {
	args := []string{"update", "--kind=" + release.KindInfrastructure, "--ref=" + ref}
	if o.includeBusy {
		args = append(args, "--include-busy")
	}
	if o.skipWorkspaces {
		args = append(args, "--skip-workspaces")
	}
	args = append(args, "--selected")
	if o.hostname != "" {
		args = append(args, o.hostname)
	}
	return args
}

// inheritSelectedRef returns the options with ref set to selected, the ref an
// older updater's re-exec carried in the environment, unless --ref was given.
func (o updateOptions) inheritSelectedRef(selected string) updateOptions {
	if o.ref == "" {
		o.ref = selected
	}
	return o
}

// handoffEnv needs nothing beyond this process's environment.
func (o updateOptions) handoffEnv() []string {
	return nil
}

// legacyHandoff hands a release that predates remote-infra to its own
// infra/update.sh the way that release's updater re-executed itself after
// selecting it: FUTRX_UPDATE_REEXECED=1 with FUTRX_UPDATE_SELECTED_REF makes
// it converge the checked-out release without selecting again. The ref
// travels in the environment; the hostname and flags are passed on, and
// FUTRX_INSTALL_DIR, FUTRX_LEGACY_INSTALL_DIR and FUTRX_UPDATE_PROGRESS_PATH
// are inherited.
func (o updateOptions) legacyHandoff(selection release.Selection) (shellHandoff, error) {
	var args []string
	if o.hostname != "" {
		args = append(args, o.hostname)
	}
	if o.includeBusy {
		args = append(args, "--include-busy")
	}
	if o.skipWorkspaces {
		args = append(args, "--skip-workspaces")
	}
	return shellHandoff{
		script: filepath.Join("infra", "update.sh"),
		role:   "shell updater",
		args:   args,
		env:    []string{legacyReexecVariable + "=1", legacySelectedRefVariable + "=" + selection.Ref},
	}, nil
}
