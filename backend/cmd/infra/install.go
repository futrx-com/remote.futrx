package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/apt"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/caddy"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/gotool"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/health"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/installation"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/lxd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/migration"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/network"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/shellquote"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/sshd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/swap"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
	containerimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// installer converges a host once its release is selected and that release's
// Go is installed. Every step is idempotent, but a re-run is not an
// application-only deployment: it can change host configuration and restart
// the backend.
type installer struct {
	// runner runs host commands.
	runner host.Runner
	// console prints progress.
	console host.Console
	// options are the parsed installer options.
	options installOptions
	// root prefixes every system path; "/" outside tests.
	root string
	// dns checks the public A record and detects the server's address.
	dns publicResolver
	// health waits for the restarted backend.
	health healthWaiter
	// conversations migrates conversation storage.
	conversations conversationStore
	// apt installs packages with the Caddy 402 refresh recovery.
	apt apt.APT
	// swap provisions a swap file.
	swap swap.Provisioner
	// lxd installs and initializes LXD.
	lxd lxd.Installer
	// caddyInstaller installs Caddy when it is missing.
	caddyInstaller caddy.Installer
	// caddySite renders the live Caddyfile.
	caddySite caddy.Site
	// sshd hardens SSH.
	sshd sshd.Hardener
	// sleep waits between LXD readiness probes.
	sleep func(time.Duration)
}

// localHostname is reserved for --local. The systemd unit's BASE_URL
// carries this choice across infrastructure updates.
const localHostname = "remote.localhost"

// installOptions are what infra/install.sh, an update, or an older release's
// hand-off asks the installer to converge. The flags they render
// (selectedArgs) are a cross-release contract.
type installOptions struct {
	// hostname is the public hostname, a DNS name (checkHostname).
	hostname string
	// installDir is the installed checkout.
	installDir string
	// servicePort is the backend's loopback port.
	servicePort string
	// checkoutRef is the release tag or candidate SHA to select, or, with
	// selected, the one already selected; empty selects the latest release.
	checkoutRef string
	// osID is ID from /etc/os-release; empty reads it.
	osID string
	// googleClientID enables Google sign-in for invited users.
	googleClientID string
	// googleClientSecret pairs with googleClientID. It arrives in the
	// environment, never in argv.
	googleClientSecret string
	// local configures private DNS, listeners and certificate trust.
	local bool
	// skipDNSCheck skips the public DNS check.
	skipDNSCheck bool
	// rebuildBaseImage rebuilds a published base image whose recipe changed.
	rebuildBaseImage bool
	// selected means the checkout is already at checkoutRef, so no release
	// is selected and no hand-off happens.
	selected bool
}

// publicResolver checks public DNS. network.PublicDNS implements it.
type publicResolver interface {
	// ServerIPv4 detects this server's public IPv4 address, or "".
	ServerIPv4(ctx context.Context) string
	// ResolveA returns the public A records for name.
	ResolveA(ctx context.Context, name string) ([]string, error)
}

// oauthConfig is data/oauth.json.
type oauthConfig struct {
	// GoogleClientID is the OAuth client ID.
	GoogleClientID string `json:"googleClientId"`
	// GoogleClientSecret is the OAuth client secret.
	GoogleClientSecret string `json:"googleClientSecret"`
}

// basePackages are the APT packages Remote itself needs on the host. Tools
// that exist for one optional installable application are not listed: the
// application declares its own host tool and Remote downloads it,
// checksum-pinned, when someone installs that application.
var basePackages = []string{"git", "curl", "ca-certificates", "gnupg", "jq", "tmux", "dnsutils", "unzip", "openssl"}

// ipv4HealUnits are the IPv4 heal service and the timer that runs it.
var ipv4HealUnits = []string{"lxc-ipv4-heal.service", "lxc-ipv4-heal.timer"}

// installUsage is the install help text.
const installUsage = `Usage: remote-infra install (--hostname=<host> | --local) --install-dir=<dir> [options]

Converges the host after infra/install.sh has bootstrapped it. Unless
--selected is given, it first selects the release (--checkout-ref, or the
latest release tag) and, when that moves the checkout, hands over to the
selected release's own remote-infra. A release that predates remote-infra
(0.47.0 or earlier) is refused before the checkout moves; install it with
that release's own installer.

Options:
  --local                    use remote.localhost and trust the local Caddy CA
  --service-port=<port>      backend loopback port (default 7682)
  --checkout-ref=<ref>       release tag or 40-character candidate SHA
  --os-id=<id>               /etc/os-release ID (read from the host when absent)
  --google-client-id=<id>    enable Google sign-in; the secret comes from
                             FUTRX_GOOGLE_CLIENT_SECRET
  --skip-dns-check           skip the public DNS check
  --rebuild-base-image       rebuild a published base image if its recipe changed
  --selected                 the checkout is already at --checkout-ref

--selected is a cross-release contract: an older remote-infra execs a newer
one with it, so these options must stay backward compatible.
`

const (
	// googleSecretVariable carries the Google client secret, which never
	// appears in argv.
	googleSecretVariable = "FUTRX_GOOGLE_CLIENT_SECRET"
	// legacyInstallerBaseURL serves a release's own infra/install.sh by
	// commit, for releases that predate remote-infra.
	legacyInstallerBaseURL = "https://raw.githubusercontent.com/futrx-com/remote.futrx"
)

// runInstall is the install subcommand.
func runInstall(ctx context.Context, args []string) error {
	if helpRequested(args) {
		fmt.Print(installUsage)
		return nil
	}
	// Read the secret first and drop it, so no child process inherits it.
	secret := os.Getenv(googleSecretVariable)
	os.Unsetenv(googleSecretVariable)
	options, err := parseInstallOptions(args, secret)
	if err != nil {
		return err
	}
	if (options.googleClientID == "") != (options.googleClientSecret == "") {
		host.Stdio().Error("Google OAuth requires both a client ID and a client secret.")
		return exitStatus(1)
	}
	if err := requireRoot("this installer"); err != nil {
		return err
	}
	console := host.Stdio()
	environment := newHostEnvironment(options.installDir)
	if options.osID == "" {
		if options.osID, err = environment.distribution(); err != nil {
			return err
		}
	}
	environment.apply()
	runner := host.Exec{}
	legacyDir := envOr(defaultLegacyInstallDir, "FUTRX_LEGACY_INSTALL_DIR")
	if _, err := installation.NewMigration(options.installDir, legacyDir, os.Stdout).Run(); err != nil {
		return err
	}
	if options.needsSelection() {
		selection, err := newHandoff(runner, console, options.installDir).SelectRelease(ctx, options.checkoutRef, options)
		if errors.Is(err, release.ErrNoRelease) {
			console.Error("No complete numeric release tag is available for installation.")
			return exitStatus(1)
		}
		if err != nil {
			return err
		}
		options.checkoutRef, options.selected = selection.Ref, true
	}
	return newInstaller(runner, console, options, "/").Run(ctx)
}

// parseInstallOptions reads the install flags; secret is the Google client
// secret from the environment.
func parseInstallOptions(args []string, secret string) (installOptions, error) {
	parsed, err := parseArguments(args, argumentSpec{
		values: []string{"hostname", "install-dir", "service-port", "checkout-ref", "os-id", "google-client-id"},
		flags:  []string{"local", "skip-dns-check", "rebuild-base-image", "selected"},
	}, 1)
	if err != nil {
		return installOptions{}, err
	}
	if parsed.flags["local"] {
		if _, ok := parsed.values["hostname"]; ok {
			return installOptions{}, errors.New("--local cannot be combined with --hostname")
		}
		parsed.values["hostname"] = localHostname
	} else if strings.EqualFold(parsed.values["hostname"], localHostname) {
		return installOptions{}, fmt.Errorf("use --local to install %s", localHostname)
	}
	if err := requireValues(parsed, "hostname", "install-dir"); err != nil {
		return installOptions{}, err
	}
	if err := checkHostname(parsed.values["hostname"]); err != nil {
		return installOptions{}, err
	}
	options := installOptions{
		hostname:           parsed.values["hostname"],
		installDir:         parsed.values["install-dir"],
		servicePort:        parsed.values["service-port"],
		checkoutRef:        parsed.values["checkout-ref"],
		osID:               parsed.values["os-id"],
		googleClientID:     parsed.values["google-client-id"],
		googleClientSecret: secret,
		local:              parsed.flags["local"],
		skipDNSCheck:       parsed.flags["skip-dns-check"] || parsed.flags["local"],
		rebuildBaseImage:   parsed.flags["rebuild-base-image"],
		selected:           parsed.flags["selected"],
	}
	if options.servicePort == "" {
		options.servicePort = defaultServicePort
	}
	return options, nil
}

// newInstaller wires the real convergence steps, with every system path
// under root.
func newInstaller(r host.Runner, console host.Console, options installOptions, root string) *installer {
	aptGet := apt.New(r, console, aptShim(options.installDir)...)
	conversations := migration.NewConversations(r, console)
	conversations.UpgradePageDir = filepath.Join(root, envOr(migration.DefaultUpgradePageDir, "FUTRX_UPGRADE_PAGE_DIR"))
	swapProvisioner := swap.NewProvisioner(r, console)
	swapProvisioner.Config.File = filepath.Join(root, swapProvisioner.Config.File)
	swapProvisioner.Config.Fstab = filepath.Join(root, swapProvisioner.Config.Fstab)
	swapProvisioner.Config.SwappinessConf = filepath.Join(root, swapProvisioner.Config.SwappinessConf)
	swapProvisioner.Config.Meminfo = filepath.Join(root, swapProvisioner.Config.Meminfo)
	lxdInstaller := lxd.NewInstaller(r, console, options.osID)
	lxdInstaller.UIDMap = filepath.Join(root, lxdInstaller.UIDMap)
	lxdInstaller.GIDMap = filepath.Join(root, lxdInstaller.GIDMap)
	lxdInstaller.IDMapBase = idmapBase
	lxdInstaller.IDMapSize = idmapSize
	site := caddy.NewSite(r, console)
	site.LivePath = filepath.Join(root, site.LivePath)
	hardener := sshd.NewHardener(r, console)
	hardener.DropIn = filepath.Join(root, hardener.DropIn)
	hardener.PrivsepDir = filepath.Join(root, hardener.PrivsepDir)
	return &installer{
		runner:         r,
		console:        console,
		options:        options,
		root:           root,
		dns:            network.NewPublicDNS(),
		health:         health.New(os.Stderr),
		conversations:  conversations,
		apt:            aptGet,
		swap:           swapProvisioner,
		lxd:            lxdInstaller,
		caddyInstaller: caddy.NewInstaller(r, console, aptGet),
		caddySite:      site,
		sshd:           hardener,
		sleep:          time.Sleep,
	}
}

// aptShim is the command NodeSource's setup script runs as apt-get: this
// remote-infra's apt-get subcommand, so its refreshes get the same Caddy 402
// recovery. It falls back to the checkout's built binary when the running
// executable cannot be resolved.
func aptShim(installDir string) []string {
	self, err := os.Executable()
	if err != nil {
		self = filepath.Join(installDir, infraBinary)
	}
	return []string{self, "apt-get"}
}

// Run converges the host, then prints the summary.
func (i *installer) Run(ctx context.Context) error {
	if i.options.local && !systemd.NewUnit(i.runner, "systemd-resolved").IsActive(ctx) {
		return i.fail(nil, "--local requires an active systemd-resolved service for private DNS.")
	}
	if err := i.installBootUnits(ctx); err != nil {
		return err
	}
	if err := i.checkDNS(ctx); err != nil {
		return err
	}
	values, err := i.convergeHostDependencies(ctx)
	if err != nil {
		return err
	}
	authNote, err := i.buildApplication(ctx)
	if err != nil {
		return err
	}
	if err := i.applyCaddyfile(ctx, values); err != nil {
		return err
	}
	if err := i.startBackend(ctx, values); err != nil {
		return err
	}
	if err := i.ensureBaseImage(ctx); err != nil {
		return err
	}
	if !i.options.local {
		if err := i.sshd.Apply(ctx); err != nil {
			return i.fail(err, "SSH hardening failed.")
		}
	}
	if err := i.installIPv4Heal(ctx, values); err != nil {
		return err
	}
	if i.options.local {
		if err := i.caddySite.CheckLocal(ctx, values.Hostname); err != nil {
			return i.fail(err, "Local HTTPS failed. Check Caddy and local certificate trust.")
		}
	}
	i.printSummary(authNote)
	return nil
}

// installBootUnits renders the units that run remote-infra at boot before
// anything else, so a failed convergence followed by a reboot still finds
// them. Hosts upgraded from the shell installer have units pointing at the
// shell scripts (infra/lib/container-forwarding.sh, kept only as a legacy
// copy for the window before this runs, and /usr/local/sbin/lxc-ipv4-heal,
// which installIPv4Heal removes); on a Docker host that reboots without a
// working forwarding unit, FORWARD stays DROP and every container loses
// IPv4. The forwarding unit is installed unconditionally: it needs no LXD and
// does nothing where FORWARD is unrestricted. The IPv4 heal units are only
// rewritten when present; installIPv4Heal installs them once LXD and the base
// image exist.
func (i *installer) installBootUnits(ctx context.Context) error {
	values := i.templateValues()
	i.console.Step("Rendering boot units")
	if values.LocalHTTPS {
		// The bridge address may not exist when Caddy first starts at boot.
		path := filepath.Join(systemdUnitDir, "caddy.service.d", "remote-local.conf")
		if err := i.renderFile("caddy-local.conf", values, path, 0o644); err != nil {
			return i.fail(err, "Could not configure Caddy startup for local HTTPS.")
		}
	}
	if err := i.renderFile(forwardUnit, values, filepath.Join(systemdUnitDir, forwardUnit), 0o644); err != nil {
		return i.fail(err, "Could not render %s.", forwardUnit)
	}
	for _, name := range ipv4HealUnits {
		path := filepath.Join(systemdUnitDir, name)
		if !host.Exists(i.path(path)) {
			continue
		}
		if err := i.renderFile(name, values, path, 0o644); err != nil {
			return i.fail(err, "Could not render %s.", name)
		}
	}
	if err := systemd.DaemonReload(ctx, i.runner); err != nil {
		return i.fail(err, "systemd could not reload the boot units.")
	}
	// Starting it also repairs this boot when the previous unit failed.
	if err := systemd.NewUnit(i.runner, forwardUnit).Quietly().EnableNow(ctx); err != nil {
		i.console.Warn("%s could not be enabled; container IPv4 egress may not survive a reboot.", forwardUnit)
		return nil
	}
	i.console.OK("%s enabled", forwardUnit)
	return nil
}

// checkDNS verifies, best effort, that the hostname resolves to this server
// in public DNS. Caddy's ACME challenge fails without it, and this fails
// before anything is built.
func (i *installer) checkDNS(ctx context.Context) error {
	if i.options.skipDNSCheck {
		return nil
	}
	hostname := i.options.hostname
	i.console.Step("Checking DNS: %s", hostname)
	serverIP := i.dns.ServerIPv4(ctx)
	if serverIP == "" {
		i.console.Warn("Could not detect this server's public IPv4 — skipping DNS check.")
		return nil
	}
	addresses, _ := i.dns.ResolveA(ctx, hostname)
	if len(addresses) == 0 {
		i.console.Error("%s does not resolve in public DNS.", hostname)
		i.console.Errorf("  Server's public IPv4: %s\n", serverIP)
		i.console.Errorf("  Add an A record for %s → %s and wait for propagation.\n", hostname, serverIP)
		i.console.Errorf("  Or re-run with --skip-dns-check (Cloudflare proxy / tunnels / etc).\n")
		return exitStatus(1)
	}
	if !contains(addresses, serverIP) {
		i.console.Error("%s resolves to %s, not %s.", hostname, strings.Join(addresses, ","), serverIP)
		i.console.Errorf("  Update the A record or re-run with --skip-dns-check.\n")
		return exitStatus(1)
	}
	i.console.OK("%s → %s (matches this server)", hostname, serverIP)
	return nil
}

// convergeHostDependencies refreshes the package lists, installs (and so
// upgrades) the base packages, provisions swap, Node, Caddy, LXD and container
// networking, and returns the template values the later steps render.
func (i *installer) convergeHostDependencies(ctx context.Context) (templateValues, error) {
	values := i.templateValues()
	// Always refresh, as the shell installer did: an installed package's
	// lists can be stale, and the Caddy 402 recovery runs here.
	if err := i.apt.Refresh(ctx); err != nil {
		return values, i.fail(err, "APT package list refresh failed.")
	}
	// Installed unconditionally, as the shell installer did: apt-get install
	// also upgrades them, keeping ca-certificates, openssl and curl current.
	if err := i.apt.Install(ctx, basePackages...); err != nil {
		return values, i.fail(err, "Base package installation failed.")
	}
	if i.options.local && desktopUser() != "" {
		if err := i.apt.Install(ctx, "libnss3-tools"); err != nil {
			return values, i.fail(err, "Could not install certutil for local HTTPS.")
		}
	}
	// Several dev servers starting at once produce a short RSS spike a
	// swapless box cannot survive. Provision swap before the memory-heavy
	// builds below. Some hosts cannot have swap at all (swapon is refused
	// inside containers; some btrfs and zfs setups reject the file), so a
	// failure only warns.
	if err := i.swap.Ensure(ctx); err != nil {
		i.console.Warn("Swap provisioning failed; continuing without it: %v", err)
	}
	if err := i.apt.EnsureNode(ctx, i.console, harnessprovisioning.MustPin("NODE_MAJOR"), harnessprovisioning.MustPin("NODE_MIN_VERSION")); err != nil {
		return values, i.fail(err, "Node installation failed.")
	}
	if err := i.checkPorts(ctx); err != nil {
		return values, err
	}
	if _, err := i.runner.LookPath("caddy"); err != nil {
		i.console.Step("Installing Caddy (verified official GitHub package)")
		if err := i.caddyInstaller.Install(ctx); err != nil {
			return values, i.fail(err, "Caddy installation failed.")
		}
	}
	caddyVersion, err := i.runner.Output(ctx, host.Cmd("caddy", "version"))
	if err != nil {
		return values, i.fail(err, "Caddy is installed but does not run.")
	}
	i.console.OK("%s", firstLine(caddyVersion))

	// Snap runs root's lxc and lxd commands in a scope under root's user
	// manager when one is running. Without linger that manager stops when the
	// last root login session ends, killing an in-flight `lxd init` with it,
	// so linger must be on before LXD is installed or initialized.
	systemd.EnableRootLinger(ctx, i.runner, i.console)
	if err := i.lxd.Converge(ctx); err != nil {
		if errors.Is(err, lxd.ErrNestedIDMapUnavailable) {
			return values, exitStatus(1)
		}
		return values, i.fail(err, "LXD installation failed.")
	}
	if err := i.allowContainerForwarding(ctx, values); err != nil {
		return values, err
	}
	values.BridgeIP = network.BridgeIPv4(ctx, i.runner, values.Bridge)
	if values.BridgeIP == "" {
		i.console.Warn("%s bridge IP not detectable — *.dev.%s routing will fail.", values.Bridge, values.Hostname)
	}
	// Containers must reach the host API without public-IP hairpin routing
	// or inheriting a loopback entry for the hostname from /etc/hosts. This
	// is independent of --skip-dns-check (public DNS propagation).
	missing := values.BridgeIP
	if missing == "" {
		missing = "missing"
	}
	i.console.Step("Configuring %s DNS: %s → %s", values.Bridge, values.Hostname, missing)
	bridgeDNS := network.NewBridgeDNS(i.runner)
	bridgeDNS.Wildcard = i.options.local
	if err := bridgeDNS.Ensure(ctx, values.Bridge, values.Hostname, values.BridgeIP); err != nil {
		return values, i.fail(err, "Container API DNS setup failed; stopping host convergence.")
	}
	i.console.OK("bridge DNS resolves %s only to %s", values.Hostname, values.BridgeIP)

	resolved := systemd.NewUnit(i.runner, "systemd-resolved")
	if values.BridgeIP != "" && resolved.IsActive(ctx) {
		i.console.Step("systemd-resolved drop-in for *.lxd → %s", values.BridgeIP)
		if err := i.renderFile("lxd-resolved.conf", values, resolvedDropInPath, 0o644); err != nil {
			return values, err
		}
		if err := resolved.Restart(ctx); err != nil {
			return values, err
		}
	}
	return values, nil
}

// checkPorts refuses listeners that conflict with Caddy.
func (i *installer) checkPorts(ctx context.Context) error {
	ports := []string{"80", "443"}
	if i.options.local {
		ports = []string{"443"}
	}
	i.console.Step("Checking Caddy ports %s", strings.Join(ports, ", "))
	listening, _ := i.runner.Output(ctx, host.Cmd("ss", "-tlnp"))
	for _, port := range ports {
		owner := portConflict(listening, port, i.options.local)
		if owner == "" {
			continue
		}
		i.console.Error("Port %s is already in use by another process.", port)
		i.console.Errorf("\n  %s\n\n  Free the address Caddy needs, then re-run the installer. Inspect listeners with:\n    sudo ss -tlnp | grep ':%s '\n", owner, port)
		return exitStatus(1)
	}
	i.console.OK("Caddy ports OK")
	return nil
}

// allowContainerForwarding lets the LXD bridge through a restricted FORWARD
// chain. Docker drops forwarded IPv4 by default, which strands containers on
// IPv6 without any obvious symptom until the first IPv4-only host they need.
// installBootUnits installed the unit that reapplies the rules at boot, and
// the IPv4 heal timer reapplies them every minute.
func (i *installer) allowContainerForwarding(ctx context.Context, values templateValues) error {
	forwarding := network.Forwarding{Runner: i.runner}
	if !forwarding.Needed(ctx) {
		return nil
	}
	chain := forwarding.Chain(ctx)
	i.console.Step("FORWARD chain is restricted — allowing %s through %s", values.Bridge, chain)
	added, err := forwarding.Ensure(ctx, values.Bridge)
	if err != nil {
		i.console.Error("Could not allow %s through %s.", values.Bridge, chain)
		i.console.Errorf("  Containers would have no IPv4 egress, and the base image build would\n")
		i.console.Errorf("  fail minutes later on the first IPv4-only host it needs.\n")
		return exitStatus(1)
	}
	if len(added) > 0 {
		i.console.OK("containers can reach IPv4 (added %s rules)", chain)
	} else {
		i.console.OK("containers can reach IPv4 (%s already allows %s)", chain, values.Bridge)
	}
	return nil
}

// buildApplication converges the host agent CLIs from the selected commit's
// module catalog, builds the frontend and backend, and seeds the optional
// Google OAuth configuration. It returns the summary's authentication note.
func (i *installer) buildApplication(ctx context.Context) (string, error) {
	backendDir := filepath.Join(i.options.installDir, "backend")
	i.console.Step("Converging configured host agent CLIs")
	if err := i.module().Run(ctx, "./cmd/install-host-agents", []string{"--prefix", i.hostCLIPrefix()}); err != nil {
		return "", i.fail(err, "Host agent CLI convergence failed.")
	}
	i.console.OK("configured host agent CLIs match the selected module catalog")

	build := builder{runner: i.runner, console: i.console}
	i.console.Step("Building frontend (frontend/ → backend/public/)")
	if err := build.Frontend(ctx, i.options.installDir, 5); err != nil {
		return "", i.fail(err, "Frontend build failed.")
	}
	i.console.Step("Building backend (Go → backend/remote)")
	version, err := i.buildVersion(ctx)
	if err != nil {
		return "", err
	}
	binary := filepath.Join(backendDir, "remote")
	if err := build.Backend(ctx, i.options.installDir, version, binary); err != nil {
		return "", i.fail(err, "Backend build failed.")
	}
	if info, err := os.Stat(binary); err == nil {
		i.console.OK("%s binary", humanSize(info.Size()))
	}

	dataDir := i.dataDir()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dataDir, 0o700); err != nil {
		return "", err
	}
	oauthPath := filepath.Join(dataDir, "oauth.json")
	if i.options.googleClientID != "" && i.options.googleClientSecret != "" {
		i.console.Step("Writing Google OAuth config (data/oauth.json)")
		var config bytes.Buffer
		encoder := json.NewEncoder(&config)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(oauthConfig{GoogleClientID: i.options.googleClientID, GoogleClientSecret: i.options.googleClientSecret}); err != nil {
			return "", err
		}
		if err := host.WriteFile(oauthPath, config.Bytes(), 0o600); err != nil {
			return "", err
		}
		i.console.OK("Google sign-in enabled for invited users")
		return "Local admin authentication enabled. Google sign-in is ready for invited users.", nil
	}
	if info, err := os.Stat(oauthPath); err == nil && info.Size() > 0 {
		i.console.OK("Google sign-in enabled for invited users (using the existing configuration)")
		return "Local admin authentication enabled. Existing Google user sign-in settings were preserved.", nil
	}
	return "Local admin authentication enabled. Create the admin password on first visit.", nil
}

// applyCaddyfile renders and applies the Caddyfile.
func (i *installer) applyCaddyfile(ctx context.Context, values templateValues) error {
	i.console.Step("Rendering /etc/caddy/Caddyfile for %s", values.Hostname)
	rendered, err := renderTemplate("Caddyfile", values)
	if err != nil {
		return err
	}
	if err := i.caddySite.Apply(ctx, rendered); err != nil {
		return i.fail(err, "Caddy configuration failed.")
	}
	if values.LocalHTTPS {
		i.console.Step("Trusting Caddy's local certificate authority on this machine")
		if err := i.caddySite.TrustLocal(ctx, desktopUser()); err != nil {
			return i.fail(err, "Could not trust the local certificate authority.")
		}
	}
	return nil
}

// desktopUser is the user who invoked sudo, if any. Service updates and
// direct root installs have no desktop profile to configure.
func desktopUser() string {
	user := os.Getenv("SUDO_USER")
	if user == "root" {
		return ""
	}
	return user
}

// startBackend installs the backend's launcher, profile and unit, applies host
// and conversation migrations while the previous service still serves, then
// starts or restarts the service and waits for it. A failed start rolls back
// to the legacy unit when the conversation store allows it.
func (i *installer) startBackend(ctx context.Context, values templateValues) error {
	binary := filepath.Join(i.options.installDir, "backend", "remote")
	unitPath := filepath.Join(systemdUnitDir, defaultServiceName)
	legacyUnitPath := filepath.Join(systemdUnitDir, legacyServiceName)

	// Shell commands need the same installation settings as the service.
	i.console.Step("Installing %s", launcherPath)
	if err := os.MkdirAll(i.path(filepath.Dir(launcherPath)), 0o755); err != nil {
		return i.fail(err, "Could not install %s.", launcherPath)
	}
	if err := host.WriteFile(i.path(launcherPath), systemd.Launcher(values.Hostname, i.options.installDir), 0o755); err != nil {
		return i.fail(err, "Could not install %s.", launcherPath)
	}
	i.console.Step("Rendering %s", hostCLIProfilePath)
	if err := i.renderFile("remote-futrx-host-clis.sh", values, hostCLIProfilePath, 0o644); err != nil {
		return err
	}
	i.console.Step("Rendering %s", unitPath)
	if err := i.renderFile("remote.futrx.service", values, unitPath, 0o644); err != nil {
		return err
	}
	if err := systemd.DaemonReload(ctx, i.runner); err != nil {
		return err
	}

	// One-time release scripts prepare server state the new binary expects on
	// its first start. Run them while the previous service is still serving,
	// so a failure leaves it running and a rerun resumes from the last receipt.
	i.console.Step("Applying host migrations")
	migrationRelease, err := i.releaseCheckout().BuildVersion(ctx, i.options.checkoutRef)
	if err == nil {
		err = migration.Host{Runner: i.runner}.Run(ctx, i.options.installDir, i.dataDir(), migrationRelease, false)
	}
	if err != nil {
		return i.fail(err, "A host migration failed; %s was not restarted. Fix the reported problem and rerun the update.", defaultServiceName)
	}

	legacy, err := systemd.PrepareLegacy(ctx, i.runner, i.console.Out, legacyServiceName, i.path(legacyUnitPath))
	if err != nil {
		return i.fail(err, "Could not pause %s; the existing service was left in place.", legacyServiceName)
	}
	// Chat writers must be stopped before reading the legacy source. This
	// phase has its own lifetime; the HTTP deadline starts only below.
	i.console.Step("Migrating conversation storage and offline host data")
	if err := i.conversations.Migrate(ctx, binary, i.dataDir(), defaultServiceName, i.options.installDir, migrationRelease); err != nil {
		return i.fail(err, "Offline migration failed. Resolve the reported error and rerun the upgrade to resume chat.")
	}

	service := systemd.NewUnit(i.runner, defaultServiceName)
	action, start := "enable", service.EnableNow
	if service.IsActive(ctx) {
		if err := service.Enable(ctx); err != nil {
			return err
		}
		i.console.Step("Restarting %s", defaultServiceName)
		action, start = "restart", service.Restart
	} else {
		i.console.Step("Starting %s", defaultServiceName)
	}
	if err := start(ctx); err != nil {
		i.console.Error("%s failed to %s.", defaultServiceName, action)
		return i.abortStart(ctx, binary, legacy)
	}
	if !service.IsActive(ctx) {
		i.console.Error("Service failed to start. Recent logs:")
		return i.abortStart(ctx, binary, legacy)
	}
	i.console.Step("Health-checking backend on 127.0.0.1:%s", i.options.servicePort)
	url := "http://127.0.0.1:" + i.options.servicePort + "/"
	if err := i.health.Wait(ctx, url, healthTimeout, filepath.Join(i.dataDir(), "projects")); err != nil {
		i.console.Error("Backend did not respond on 127.0.0.1:%s before the startup deadline", i.options.servicePort)
		return i.abortStart(ctx, binary, legacy)
	}
	if err := i.conversations.ClearUpgradePage(); err != nil {
		return err
	}
	i.console.OK("backend responding")
	if err := legacy.Complete(ctx); err != nil {
		return i.fail(err, "Backend is healthy, but cleanup of %s failed.", legacyServiceName)
	}

	i.openUFW(ctx, values.Bridge)
	return nil
}

// openUFW opens an active UFW for Caddy on 80 and 443 and, as LXD documents,
// for the bridge: without those rules UFW drops the containers' DHCP and DNS
// requests to the host and their forwarded traffic. ufw skips a rule it
// already has, so reruns add nothing. A host without UFW, or with UFW
// inactive, is left alone.
func (i *installer) openUFW(ctx context.Context, bridge string) {
	if _, err := i.runner.LookPath("ufw"); err != nil {
		return
	}
	status, _ := i.runner.Output(ctx, host.Cmd("ufw", "status"))
	if !strings.Contains(status, "Status: active") {
		return
	}
	i.console.Step("Configuring UFW for Caddy and %s", bridge)
	var rules [][]string
	if !i.options.local {
		rules = append(rules, []string{"allow", "80/tcp"}, []string{"allow", "443/tcp"})
	}
	rules = append(rules,
		[]string{"allow", "in", "on", bridge},
		[]string{"route", "allow", "in", "on", bridge},
		[]string{"route", "allow", "out", "on", bridge},
	)
	for _, rule := range rules {
		if _, err := i.runner.Output(ctx, host.Cmd("ufw", rule...)); err != nil {
			i.console.Warn("ufw %s failed: %v", strings.Join(rule, " "), err)
		}
	}
}

// abortStart rolls back to the legacy service when that is storage-safe,
// shows the service's recent logs, and fails the install.
func (i *installer) abortStart(ctx context.Context, binary string, legacy *systemd.Legacy) error {
	if err := i.rollbackLegacyService(ctx, binary, legacy); err != nil {
		i.console.Error("Automatic rollback to %s also failed.", legacyServiceName)
	}
	if logs, err := i.runner.Output(ctx, host.Cmd("journalctl", "-u", defaultServiceName, "-n", "30", "--no-pager")); err == nil {
		i.console.Errorf("%s", logs)
	}
	return exitStatus(1)
}

// rollbackLegacyService restores the pre-rename service. A legacy binary
// cannot read the authoritative SQLite store, so after the cutover, or when
// its status is uncertain, the new service is stopped instead.
func (i *installer) rollbackLegacyService(ctx context.Context, binary string, legacy *systemd.Legacy) error {
	if host.Exists(filepath.Join(i.dataDir(), "conversations.sqlite")) {
		status, err := i.runner.Output(ctx, host.Cmd(binary, "storage-status").WithEnv("DATA_DIR="+i.dataDir()))
		status = strings.TrimSpace(status)
		if err != nil {
			status = "unknown"
		}
		if status != "legacy" && status != "importing" {
			i.console.Error("Conversation storage is SQLite or its status is uncertain; legacy service rollback is blocked. Recover with a SQLite-compatible release.")
			_ = systemd.NewUnit(i.runner, defaultServiceName).Stop(ctx)
			return errors.New("legacy rollback blocked by conversation storage")
		}
	}
	if err := legacy.Rollback(ctx, defaultServiceName); err != nil {
		i.console.Errorf("%v\n", err)
		return err
	}
	return nil
}

// ensureBaseImage builds the LXD image every project container launches
// from, unless it is already published and either no rebuild was requested or
// it was built from this release's recipe.
func (i *installer) ensureBaseImage(ctx context.Context) error {
	i.console.Step("Base image: %s", baseImageAlias)
	if _, err := i.runner.LookPath("lxc"); err != nil {
		i.console.Error("lxc CLI not found — LXD convergence should have installed it.")
		return exitStatus(1)
	}
	// A brand-new LXD can take a few seconds to answer after lxd init.
	for attempt := 0; attempt < 5; attempt++ {
		if _, err := i.runner.Output(ctx, host.Cmd("lxc", "info", "--resources")); err == nil {
			break
		}
		i.sleep(2 * time.Second)
	}
	if !i.options.rebuildBaseImage {
		images, _ := i.runner.Output(ctx, host.Cmd("lxc", "image", "list", "--format", "csv", baseImageAlias))
		for _, line := range strings.Split(images, "\n") {
			if strings.HasPrefix(line, baseImageAlias+",") {
				i.console.OK("%s already published — skipping build", baseImageAlias)
				return nil
			}
		}
	}
	var args []string
	if i.options.rebuildBaseImage {
		fingerprint, err := i.runner.Output(ctx, host.Cmd("lxc", "image", "get-property", baseImageAlias, containerimage.FingerprintProperty))
		if err == nil && strings.TrimSpace(fingerprint) == containerimage.Fingerprint() {
			i.console.OK("%s already matches this release's recipe — skipping build", baseImageAlias)
			return nil
		}
		i.console.Warn("Base image recipe changed or unknown — rebuilding from scratch")
		args = append(args, "-overwrite")
	}
	i.console.Step("Running cmd/build-base-image (the first build can take up to 10 minutes)")
	if err := i.module().Run(ctx, "./cmd/build-base-image", args); err != nil {
		return i.fail(err, "Base image build failed.")
	}
	i.console.OK("%s published", baseImageAlias)
	return nil
}

// installIPv4Heal installs the minutely timer that reconfigures containers
// which silently lost their IPv4 lease, and removes the shell sweep earlier
// installers wrote. A manual per-project repair also exists in the UI.
func (i *installer) installIPv4Heal(ctx context.Context, values templateValues) error {
	i.console.Step("Installing lxc-ipv4-heal (container IPv4 self-heal)")
	for _, name := range ipv4HealUnits {
		if err := i.renderFile(name, values, filepath.Join(systemdUnitDir, name), 0o644); err != nil {
			return err
		}
	}
	if err := os.Remove(i.path(legacyIPv4HealScript)); err != nil && !errors.Is(err, os.ErrNotExist) {
		i.console.Warn("Could not remove the previous %s: %v", legacyIPv4HealScript, err)
	}
	if err := systemd.DaemonReload(ctx, i.runner); err != nil {
		return err
	}
	if err := systemd.NewUnit(i.runner, "lxc-ipv4-heal.timer").EnableNow(ctx); err != nil {
		return err
	}
	i.console.OK("lxc-ipv4-heal timer active")
	return nil
}

// printSummary prints where the installation is and what to do next.
func (i *installer) printSummary(authNote string) {
	hostname := i.options.hostname
	if i.options.local {
		i.console.Printf("\nRemote installed locally at https://%s (open on this machine).\n", hostname)
		i.console.Printf("Run sudo remote setup-token and open the printed setup link on this machine.\n")
		i.console.Printf("Create the administrator account and connect a coding agent.\n")
		i.console.Printf("Apps use *.%s and previews use *.dev.%s. Restart open clients to load the local CA.\n", hostname, hostname)
		return
	}
	i.console.Printf(`
═══════════════════════════════════════════════════════════════
 ✓ Installed at:  %[1]s
 ✓ Main UI:       https://%[2]s
 ✓ Web apps:      https://<app-subdomain>--<project-slug>.%[2]s/
 ✓ Dev URLs:      https://<slug>--<port>.dev.%[2]s
 ✓ DB viewers:    lazy per project at https://<slug>--18080.dev.%[2]s
 ✓ Base image:    %[4]s (project containers launch from this)

 %[3]s

 Next:
   1. Open https://%[2]s (Caddy fetches the cert on first hit, ~10s)
   2. Create the administrator email and password
   3. Finish setup for at least one access-gate coding agent
   4. Before inviting users, configure Google sign-in in Settings → Users

 If you're on a cloud VPS with its own firewall, open 80/443 in the
 provider's console as well as UFW.

 Manage:
   systemctl status   remote.futrx
   systemctl status   caddy
   journalctl -u      remote.futrx -f

 For future releases, use Settings → Updates so Remote selects the safe
 application or infrastructure path. Re-run this installer only for an
 intentional full host repair/re-convergence.
═══════════════════════════════════════════════════════════════

`, i.options.installDir, hostname, authNote, baseImageAlias)
}

// buildVersion is the version stamped into the backend: the selected release
// tag, a qa- candidate version, or "dev".
func (i *installer) buildVersion(ctx context.Context) (string, error) {
	version, err := i.releaseCheckout().BuildVersion(ctx, i.options.checkoutRef)
	if err != nil {
		return "", i.fail(nil, "Selected checkout does not match its requested release or candidate ref.")
	}
	return version, nil
}

// renderFile renders a template to a system path.
func (i *installer) renderFile(name string, values templateValues, path string, mode os.FileMode) error {
	rendered, err := renderTemplate(name, values)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(i.path(filepath.Dir(path)), 0o755); err != nil {
		return err
	}
	return host.WriteFile(i.path(path), rendered, mode)
}

// fail prints err's details and a styled summary line, and fails the install.
func (i *installer) fail(err error, format string, args ...any) error {
	if err != nil {
		i.console.Errorf("%v\n", err)
	}
	i.console.Error(format, args...)
	return exitStatus(1)
}

// templateValues are the values every rendered file shares.
func (i *installer) templateValues() templateValues {
	return templateValues{
		Hostname:       i.options.hostname,
		HostnameRegexp: hostnameRegexp(i.options.hostname),
		InstallDir:     i.options.installDir,
		ServicePort:    i.options.servicePort,
		LocalHTTPS:     i.options.local,
		Bridge:         lxd.Bridge,
		HostCLIBinDir:  filepath.Join(i.hostCLIPrefix(), "bin"),
	}
}

// hostCLIPrefix is where Remote installs the host agent CLIs.
func (i *installer) hostCLIPrefix() string {
	return filepath.Join(i.options.installDir, "data", "host-clis")
}

// module is the checkout's Go module.
func (i *installer) module() gotool.Module {
	return gotool.NewModule(i.runner, filepath.Join(i.options.installDir, "backend"))
}

// releaseCheckout reads the release state of the installed checkout.
func (i *installer) releaseCheckout() release.Checkout {
	return release.Checkout{Repo: git.Open(i.runner, i.options.installDir)}
}

// dataDir is the installation's data directory.
func (i *installer) dataDir() string {
	return filepath.Join(i.options.installDir, "data")
}

// path places a system path under the installer's root.
func (i *installer) path(path string) string {
	return filepath.Join(i.root, path)
}

// portConflict returns the first conflicting listener from ss -tlnp.
func portConflict(output, port string, localHTTPS bool) string {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || strings.Contains(line, `("caddy",`) {
			continue
		}
		address := fields[3]
		separator := strings.LastIndexAny(address, ":.")
		if separator < 0 || address[separator+1:] != port {
			continue
		}
		// Local HTTPS uses only 127.0.0.1 within 127/8. Keep checking
		// wildcard and bridge listeners, and all HTTP redirect listeners.
		ip := address[:separator]
		if localHTTPS && port == "443" && strings.HasPrefix(ip, "127.") && ip != "127.0.0.1" {
			continue
		}
		return line
	}
	return ""
}

// firstLine returns the first line of s.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

// humanSize formats a byte count like ls -lh.
func humanSize(size int64) string {
	units := []string{"", "K", "M", "G"}
	value := float64(size)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d", size)
	}
	if value < 10 {
		return fmt.Sprintf("%.1f%s", value, units[unit])
	}
	return fmt.Sprintf("%.0f%s", value, units[unit])
}

// selectedArgs renders the options for the selected release's remote-infra:
// the install subcommand, every option, --checkout-ref=ref and --selected.
// The secret is not among them; handoffEnv carries it.
func (o installOptions) selectedArgs(ref string) []string {
	target := "--hostname=" + o.hostname
	if o.local {
		target = "--local"
	}
	args := []string{
		"install",
		target,
		"--install-dir=" + o.installDir,
		"--service-port=" + o.servicePort,
		"--os-id=" + o.osID,
		"--checkout-ref=" + ref,
	}
	if o.skipDNSCheck {
		args = append(args, "--skip-dns-check")
	}
	if o.googleClientID != "" {
		args = append(args, "--google-client-id="+o.googleClientID)
	}
	if o.rebuildBaseImage {
		args = append(args, "--rebuild-base-image")
	}
	return append(args, "--selected")
}

// needsSelection reports whether the release must still be selected. A
// legacy hand-off marked the checkout selected without naming a ref; that is
// not proof an immutable release was selected.
func (o installOptions) needsSelection() bool {
	return !o.selected || o.checkoutRef == ""
}

// legacyHandoff refuses a release that predates remote-infra before the
// checkout moves. Its installer expects its credentials on an inherited
// descriptor, which is not worth keeping for a downgrade, so the operator
// runs that release's own installer instead. That installer only selects a
// full commit SHA, so the command names the resolved commit.
func (o installOptions) legacyHandoff(selection release.Selection) (shellHandoff, error) {
	if o.local {
		return shellHandoff{}, fmt.Errorf("%s does not support --local", selection.Ref)
	}
	command := fmt.Sprintf("curl -fsSL %s/%s/infra/install.sh | sudo bash -s -- %s --ref=%s",
		legacyInstallerBaseURL, selection.Commit, shellquote.Quote(o.hostname), selection.Commit)
	if o.skipDNSCheck {
		command += " --skip-dns-check"
	}
	return shellHandoff{}, fmt.Errorf("%s predates remote-infra, so this installer cannot install it; the checkout was not changed.\n"+
		"Run that release's own installer instead (add --google-client-id/--google-client-secret if you use Google sign-in):\n  %s",
		selection.Ref, command)
}

// handoffEnv passes the Google client secret on in the environment.
func (o installOptions) handoffEnv() []string {
	if o.googleClientSecret == "" {
		return nil
	}
	return []string{googleSecretVariable + "=" + o.googleClientSecret}
}
