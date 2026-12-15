// infra converges a Remote host: install, update (application or
// infrastructure), the workspace upgrader, and the small commands systemd
// units and QA scripts run.
//
// The shell entry points in infra/ keep only what must run before Go exists
// on a host: install.sh clones main, installs that checkout's pinned Go and
// execs `remote-infra install`; update.sh installs its checkout's Go pin and
// execs `remote-infra update --kind=infrastructure`. Both commands then
// select the release and, when that moves the checkout, hand over to the
// selected release's own remote-infra (handoff.go):
//
//	install              select the release and converge the host
//	update               update to a release (the backend's updater, update.sh)
//	deploy-app           deploy a same-major/minor release (update --kind=application)
//	upgrade-workspaces   rebake the base image and recycle project containers
//	forward-containers   allow the LXD bridge through a restricted FORWARD chain
//	heal-container-ipv4  reconfigure containers that lost their IPv4 lease
//	apt-get              apt-get with the Caddy 402 recovery, for NodeSource's setup
//
// and, for QA scripts that drive pieces of a deployment over SSH:
//
//	wait-healthy, build-version, host-migrations, check-storage,
//	migrate-conversations, rollback-safe, clear-upgrade-page
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

// command is one subcommand.
type command struct {
	// summary is the one-line help text.
	summary string
	// run executes the subcommand with its arguments.
	run func(ctx context.Context, args []string) error
}

// exitStatus is an error whose message the command already printed; main
// exits with the status without printing anything more.
type exitStatus int

// arguments are parsed --name[=value] options and positional arguments.
type arguments struct {
	// values holds --name=value options.
	values map[string]string
	// flags holds --name options without a value.
	flags map[string]bool
	// positional holds the remaining arguments in order.
	positional []string
}

// argumentSpec names the options a subcommand accepts.
type argumentSpec struct {
	// values are options that take =value.
	values []string
	// flags are boolean options.
	flags []string
}

// ipLiteralHostnamePattern matches what infra/install.sh rejects as a
// hostname: a dotted IPv4 address or a bracketed IPv6 one.
var ipLiteralHostnamePattern = regexp.MustCompile(`^([0-9]{1,3}\.){3}[0-9]{1,3}$|^\[.*\]$`)

// commands are the subcommands by name.
var commands = map[string]command{
	"install":               {"select the release and converge the host (infra/install.sh)", runInstall},
	"update":                {"update to a release (application or infrastructure; infra/update.sh)", runUpdate},
	"deploy-app":            {"deploy a same-major/minor application release (update --kind=application)", runDeployApp},
	"upgrade-workspaces":    {"rebake the base image and recycle project containers", runUpgradeWorkspaces},
	"forward-containers":    {"allow the LXD bridge through a restricted FORWARD chain (boot unit)", runForwardContainers},
	"heal-container-ipv4":   {"reconfigure containers that lost their IPv4 lease (timer unit)", runHealContainerIPv4},
	"wait-healthy":          {"wait for the backend's HTTP endpoint", runWaitHealthy},
	"build-version":         {"print the version a backend built from a checkout embeds", runBuildVersion},
	"host-migrations":       {"apply pending one-time host migrations", runHostMigrations},
	"check-storage":         {"refuse a binary that cannot read the conversation store", runCheckStorage},
	"migrate-conversations": {"migrate conversation storage with chat paused", runMigrateConversations},
	"rollback-safe":         {"report whether restoring a previous binary is storage-safe", runRollbackSafe},
	"clear-upgrade-page":    {"remove the public upgrade page Caddy serves during restarts", runClearUpgradePage},
	"apt-get":               {"run apt-get with the Caddy 402 refresh recovery (NodeSource shim)", runAptGet},
}

func main() {
	if len(os.Args) < 2 || os.Args[1] == "-h" || os.Args[1] == "--help" || os.Args[1] == "help" {
		usage()
		if len(os.Args) < 2 {
			os.Exit(2)
		}
		return
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	// Cancel on interrupt so deferred cleanup runs, like the shell's EXIT traps.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := cmd.run(ctx, os.Args[2:])
	stop()
	if err == nil {
		return
	}
	var status exitStatus
	if errors.As(err, &status) {
		os.Exit(int(status))
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// usage lists the subcommands.
func usage() {
	names := make([]string, 0, len(commands))
	for name := range commands {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Fprintln(os.Stderr, "Usage: remote-infra <command> [options]")
	fmt.Fprintln(os.Stderr)
	for _, name := range names {
		fmt.Fprintf(os.Stderr, "  %-22s %s\n", name, commands[name].summary)
	}
}

// parseArguments parses args against spec. An unknown --option prints
// "unknown flag: ..." and fails with unknownStatus, as the shell scripts did.
func parseArguments(args []string, spec argumentSpec, unknownStatus int) (arguments, error) {
	parsed := arguments{values: map[string]string{}, flags: map[string]bool{}}
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") {
			parsed.positional = append(parsed.positional, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		switch {
		case hasValue && contains(spec.values, name):
			parsed.values[name] = value
		case !hasValue && contains(spec.flags, name):
			parsed.flags[name] = true
		default:
			fmt.Fprintf(os.Stderr, "unknown flag: %s\n", arg)
			return parsed, exitStatus(unknownStatus)
		}
	}
	return parsed, nil
}

// checkHostname rejects an IP address given as the public hostname, as
// infra/install.sh does. Let's Encrypt rejects IP identifiers: a Caddyfile
// with an IP hostname loads but never gets a certificate, taking the site
// down silently.
func checkHostname(hostname string) error {
	if !ipLiteralHostnamePattern.MatchString(hostname) && net.ParseIP(hostname) == nil {
		return nil
	}
	return fmt.Errorf("hostname must be a DNS name, not an IP address (got: %s)\n"+
		"  Let's Encrypt cannot issue certs for IPs and your site will lose TLS.", hostname)
}

// requireRoot fails unless the process runs as root, with the shell's
// "<subject> needs root; rerun with sudo".
func requireRoot(subject string) error {
	if os.Geteuid() != 0 {
		fmt.Fprintf(os.Stderr, "%s needs root; rerun with sudo\n", subject)
		return exitStatus(1)
	}
	return nil
}

// helpRequested reports whether args ask for a subcommand's help.
func helpRequested(args []string) bool {
	return contains(args, "-h") || contains(args, "--help")
}

// envOr returns the first non-empty environment variable among names, or
// fallback.
func envOr(fallback string, names ...string) string {
	for _, name := range names {
		if value := os.Getenv(name); value != "" {
			return value
		}
	}
	return fallback
}

// Error describes the status for logs; main never prints it.
func (e exitStatus) Error() string {
	return fmt.Sprintf("exit status %d", int(e))
}

// contains reports whether names includes name.
func contains(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}
