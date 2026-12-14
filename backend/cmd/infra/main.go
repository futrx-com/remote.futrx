// infra converges a Remote host: the installer's host configuration, the
// application-only release deployer, the workspace upgrader, and the small
// commands systemd units and QA scripts run.
//
// The shell entry points in infra/ keep only what must run before Go exists
// on a host or what deployed releases call by path: the curl|bash bootstrap,
// checkout selection, base APT packages and the pinned Go toolchain. They hand
// everything else to this command:
//
//	install              converge the host after infra/install.sh bootstraps it
//	deploy-app           deploy a same-major/minor release (infra/deploy-app.sh)
//	upgrade-workspaces   rebake the base image and recycle project containers
//	forward-containers   allow the LXD bridge through a restricted FORWARD chain
//	heal-container-ipv4  reconfigure containers that lost their IPv4 lease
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
	"os"
	"os/signal"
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

// commands are the subcommands by name.
var commands = map[string]command{
	"install":               {"converge the host after infra/install.sh bootstraps it", runInstall},
	"deploy-app":            {"deploy a same-major/minor application release", runDeployApp},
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

// requireRoot fails unless the process runs as root, with the shell's
// "<subject> needs root; rerun with sudo".
func requireRoot(subject string) error {
	if os.Geteuid() != 0 {
		fmt.Fprintf(os.Stderr, "%s needs root; rerun with sudo\n", subject)
		return exitStatus(1)
	}
	return nil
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
