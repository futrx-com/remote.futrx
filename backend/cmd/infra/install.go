package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/apt"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/caddy"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/health"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/lxd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/migration"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/network"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/sshd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/swap"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/systemd"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// installer converges a host after infra/install.sh has selected the checkout
// and installed the base packages and Go. Every step is idempotent, but a
// re-run is not an application-only deployment: it can change host
// configuration and restart the backend.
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
	// apt runs APT through infra/lib/host-apt.sh.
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

// installOptions are what infra/install.sh hands over.
type installOptions struct {
	// hostname is the public hostname, already validated by the shell.
	hostname string
	// installDir is the selected checkout.
	installDir string
	// servicePort is the backend's loopback port.
	servicePort string
	// checkoutRef is the release tag or candidate SHA step 00 selected.
	checkoutRef string
	// osID is ID from /etc/os-release.
	osID string
	// googleClientID enables Google sign-in for invited users.
	googleClientID string
	// googleClientSecret pairs with googleClientID.
	googleClientSecret string
	// skipDNSCheck skips the public DNS check.
	skipDNSCheck bool
	// rebuildBaseImage rebuilds the base image even when it is published.
	rebuildBaseImage bool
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

// portListenerPattern matches a local address listening on a port in ss
// output.
var portListenerPattern = regexp.MustCompile(`[:.](\d+)$`)

// runInstall is the install subcommand.
func runInstall(ctx context.Context, args []string) error {
	// Read the secret first and drop it, so no child process inherits it.
	secret := os.Getenv("FUTRX_GOOGLE_CLIENT_SECRET")
	os.Unsetenv("FUTRX_GOOGLE_CLIENT_SECRET")
	parsed, err := parseArguments(args, argumentSpec{
		values: []string{"hostname", "install-dir", "service-port", "checkout-ref", "os-id", "google-client-id"},
		flags:  []string{"skip-dns-check", "rebuild-base-image"},
	}, 1)
	if err != nil {
		return err
	}
	if err := requireValues(parsed, "hostname", "install-dir", "os-id"); err != nil {
		return err
	}
	options := installOptions{
		hostname:           parsed.values["hostname"],
		installDir:         parsed.values["install-dir"],
		servicePort:        parsed.values["service-port"],
		checkoutRef:        parsed.values["checkout-ref"],
		osID:               parsed.values["os-id"],
		googleClientID:     parsed.values["google-client-id"],
		googleClientSecret: secret,
		skipDNSCheck:       parsed.flags["skip-dns-check"],
		rebuildBaseImage:   parsed.flags["rebuild-base-image"],
	}
	if options.servicePort == "" {
		options.servicePort = defaultServicePort
	}
	if (options.googleClientID == "") != (options.googleClientSecret == "") {
		host.Stdio().Error("Google OAuth requires both a client ID and a client secret.")
		return exitStatus(1)
	}
	if err := requireRoot("this installer"); err != nil {
		return err
	}
	os.Setenv("DEBIAN_FRONTEND", "noninteractive")
	i := newInstaller(host.Exec{}, host.Stdio(), options, "/")
	return i.Run(ctx)
}

// newInstaller wires the real convergence steps, with every system path
// under root.
func newInstaller(r host.Runner, console host.Console, options installOptions, root string) *installer {
	aptGet := apt.New(r, filepath.Join(options.installDir, "infra", "lib", "host-apt.sh"))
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

// Run converges the host, then prints the summary.
func (i *installer) Run(ctx context.Context) error {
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
	if err := i.sshd.Apply(ctx); err != nil {
		return i.fail(err, "SSH hardening failed.")
	}
	if err := i.installIPv4Heal(ctx, values); err != nil {
		return err
	}
	i.printSummary(authNote)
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

// convergeHostDependencies provisions swap, Node, Caddy, LXD and container
// networking, and returns the template values the later steps render.
func (i *installer) convergeHostDependencies(ctx context.Context) (templateValues, error) {
	values := i.templateValues()
	// Several dev servers starting at once produce a short RSS spike a
	// swapless box cannot survive. Provision swap before the memory-heavy
	// builds below.
	if err := i.swap.Ensure(ctx); err != nil {
		return values, i.fail(err, "Swap provisioning failed.")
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
	if err := network.NewBridgeDNS(i.runner).Ensure(ctx, values.Bridge, values.Hostname, values.BridgeIP); err != nil {
		return values, i.fail(err, "Container API DNS setup failed; stopping host convergence.")
	}
	i.console.OK("bridge DNS resolves %s only to %s", values.Hostname, values.BridgeIP)

	if values.BridgeIP != "" && i.runner.Run(ctx, host.Cmd("systemctl", "is-active", "--quiet", "systemd-resolved")) == nil {
		i.console.Step("systemd-resolved drop-in for *.lxd → %s", values.BridgeIP)
		if err := i.renderFile("lxd-resolved.conf", values, resolvedDropInPath, 0o644); err != nil {
			return values, err
		}
		if err := i.runner.Run(ctx, host.Cmd("systemctl", "restart", "systemd-resolved")); err != nil {
			return values, err
		}
	}
	return values, nil
}

// checkPorts fails when something other than Caddy holds port 80 or 443.
func (i *installer) checkPorts(ctx context.Context) error {
	i.console.Step("Checking ports 80 + 443 are free (or held by Caddy)")
	listening, _ := i.runner.Output(ctx, host.Cmd("ss", "-tln"))
	for _, port := range []string{"80", "443"} {
		if !portListening(listening, port) {
			continue
		}
		processes, _ := i.runner.Output(ctx, host.Cmd("ss", "-tlnp"))
		owner := ""
		for _, line := range strings.Split(processes, "\n") {
			if strings.Contains(line, ":"+port+" ") || strings.Contains(line, "."+port+" ") {
				owner = line
				break
			}
		}
		if strings.Contains(owner, "caddy") {
			continue
		}
		i.console.Error("Port %s is already in use by another process.", port)
		i.console.Errorf("\n  %s\n\n  Caddy needs ports 80 and 443 exclusively. Stop the other service first:\n    sudo ss -tlnp | grep ':%s '\n    sudo systemctl stop <service>\n  Then re-run the installer.\n", owner, port)
		return exitStatus(1)
	}
	i.console.OK("ports 80 + 443 OK")
	return nil
}

// allowContainerForwarding lets the LXD bridge through a restricted FORWARD
// chain and installs the boot unit that reapplies the rules. Docker drops
// forwarded IPv4 by default, which strands containers on IPv6 without any
// obvious symptom until the first IPv4-only host they need.
func (i *installer) allowContainerForwarding(ctx context.Context, values templateValues) error {
	forwarding := network.Forwarding{Runner: i.runner}
	if forwarding.Needed(ctx) {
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
	}
	// Installed unconditionally; the unit self-gates on every boot.
	unit := filepath.Join(systemdUnitDir, "futrx-lxd-forward.service")
	i.console.Step("Rendering %s", unit)
	if err := i.renderFile("futrx-lxd-forward.service", values, unit, 0o644); err != nil {
		return err
	}
	if err := i.runner.Run(ctx, host.Cmd("systemctl", "daemon-reload")); err != nil {
		return err
	}
	if _, err := i.runner.Output(ctx, host.Cmd("systemctl", "enable", "--now", "futrx-lxd-forward.service")); err != nil {
		i.console.Warn("futrx-lxd-forward.service could not be enabled; container IPv4 egress may not survive a reboot.")
	}
	return nil
}

// buildApplication converges the host agent CLIs from the selected commit's
// module catalog, builds the frontend and backend, and seeds the optional
// Google OAuth configuration. It returns the summary's authentication note.
func (i *installer) buildApplication(ctx context.Context) (string, error) {
	backendDir := filepath.Join(i.options.installDir, "backend")
	i.console.Step("Converging configured host agent CLIs")
	if err := i.runner.Run(ctx, host.Cmd("go", "run", "./cmd/install-host-agents", "--prefix", i.hostCLIPrefix()).In(backendDir)); err != nil {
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
	return nil
}

// startBackend installs the backend's launcher, profile and unit, applies host
// and conversation migrations while the previous service still serves, then
// starts or restarts the service and waits for it. A failed start rolls back
// to the legacy unit when the conversation store allows it.
func (i *installer) startBackend(ctx context.Context, values templateValues) error {
	systemd.EnableRootLinger(ctx, i.runner, i.console)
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
	if err := i.runner.Run(ctx, host.Cmd("systemctl", "daemon-reload")); err != nil {
		return err
	}

	// One-time release scripts prepare server state the new binary expects on
	// its first start. Run them while the previous service is still serving,
	// so a failure leaves it running and a rerun resumes from the last receipt.
	i.console.Step("Applying host migrations")
	migrationRelease, err := release.Git{Runner: i.runner, Repo: i.options.installDir}.BuildVersion(ctx, i.options.checkoutRef)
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
	i.console.Step("Migrating conversation storage")
	if err := i.conversations.Migrate(ctx, binary, i.dataDir(), defaultServiceName, i.options.installDir, migrationRelease); err != nil {
		return i.fail(err, "Conversation migration failed; chat remains paused. Fix the reported source issue and rerun the upgrade to resume.")
	}

	action := "enable"
	if i.runner.Run(ctx, host.Cmd("systemctl", "is-active", "--quiet", defaultServiceName)) == nil {
		if err := i.runner.Run(ctx, host.Cmd("systemctl", "enable", defaultServiceName)); err != nil {
			return err
		}
		i.console.Step("Restarting %s", defaultServiceName)
		action = "restart"
	} else {
		i.console.Step("Starting %s", defaultServiceName)
	}
	start := host.Cmd("systemctl", "restart", defaultServiceName)
	if action == "enable" {
		start = host.Cmd("systemctl", "enable", "--now", defaultServiceName)
	}
	if err := i.runner.Run(ctx, start); err != nil {
		i.console.Error("%s failed to %s.", defaultServiceName, action)
		return i.abortStart(ctx, binary, legacy)
	}
	if i.runner.Run(ctx, host.Cmd("systemctl", "is-active", "--quiet", defaultServiceName)) != nil {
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

	if _, err := i.runner.LookPath("ufw"); err == nil {
		status, _ := i.runner.Output(ctx, host.Cmd("ufw", "status"))
		if strings.Contains(status, "Status: active") {
			i.console.Step("Opening UFW for 80 + 443")
			_, _ = i.runner.Output(ctx, host.Cmd("ufw", "allow", "80/tcp"))
			_, _ = i.runner.Output(ctx, host.Cmd("ufw", "allow", "443/tcp"))
		}
	}
	return nil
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
			_ = i.runner.Run(ctx, host.Cmd("systemctl", "stop", defaultServiceName))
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
// from, unless it is already published and no rebuild was requested.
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
	args := []string{"run", "./cmd/build-base-image"}
	if i.options.rebuildBaseImage {
		i.console.Warn("Base image rebuild requested — rebuilding from scratch")
		args = append(args, "-overwrite")
	}
	i.console.Step("Running cmd/build-base-image (the first build can take up to 10 minutes)")
	if err := i.runner.Run(ctx, host.Cmd("go", args...).In(filepath.Join(i.options.installDir, "backend"))); err != nil {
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
	for _, name := range []string{"lxc-ipv4-heal.service", "lxc-ipv4-heal.timer"} {
		if err := i.renderFile(name, values, filepath.Join(systemdUnitDir, name), 0o644); err != nil {
			return err
		}
	}
	if err := os.Remove(i.path(legacyIPv4HealScript)); err != nil && !errors.Is(err, os.ErrNotExist) {
		i.console.Warn("Could not remove the previous %s: %v", legacyIPv4HealScript, err)
	}
	if err := i.runner.Run(ctx, host.Cmd("systemctl", "daemon-reload")); err != nil {
		return err
	}
	if err := i.runner.Run(ctx, host.Cmd("systemctl", "enable", "--now", "lxc-ipv4-heal.timer")); err != nil {
		return err
	}
	i.console.OK("lxc-ipv4-heal timer active")
	return nil
}

// printSummary prints where the installation is and what to do next.
func (i *installer) printSummary(authNote string) {
	hostname := i.options.hostname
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
	version, err := release.Git{Runner: i.runner, Repo: i.options.installDir}.BuildVersion(ctx, i.options.checkoutRef)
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
		Bridge:         lxd.Bridge,
		HostCLIBinDir:  filepath.Join(i.hostCLIPrefix(), "bin"),
	}
}

// hostCLIPrefix is where Remote installs the host agent CLIs.
func (i *installer) hostCLIPrefix() string {
	return filepath.Join(i.options.installDir, "data", "host-clis")
}

// dataDir is the installation's data directory.
func (i *installer) dataDir() string {
	return filepath.Join(i.options.installDir, "data")
}

// path places a system path under the installer's root.
func (i *installer) path(path string) string {
	return filepath.Join(i.root, path)
}

// portListening reports whether `ss -tln` output shows a listener on port.
func portListening(output, port string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if match := portListenerPattern.FindStringSubmatch(fields[3]); match != nil && match[1] == port {
			return true
		}
	}
	return false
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
