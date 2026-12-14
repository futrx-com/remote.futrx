package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/git"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/health"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/migration"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
)

// The subcommands in this file expose single deployment steps to the QA
// scripts, which drive a candidate build over SSH and used to source the
// shell libraries these replace. Each requires every option it names.

// runWaitHealthy waits for --url within --timeout seconds, extended for each
// project under --projects-dir.
func runWaitHealthy(ctx context.Context, args []string) error {
	values, err := requiredValues(args, []string{"url", "timeout"}, []string{"projects-dir"})
	if err != nil {
		return err
	}
	seconds, err := strconv.Atoi(values["timeout"])
	if err != nil {
		return fmt.Errorf("--timeout must be whole seconds: %w", err)
	}
	return health.New(os.Stderr).Wait(ctx, values["url"], time.Duration(seconds)*time.Second, values["projects-dir"])
}

// runBuildVersion prints the version a backend built from --checkout embeds,
// given the --ref it was selected by (may be empty).
func runBuildVersion(ctx context.Context, args []string) error {
	values, err := requiredValues(args, []string{"checkout"}, []string{"ref"})
	if err != nil {
		return err
	}
	version, err := release.Checkout{Repo: git.Open(host.Exec{}, values["checkout"])}.BuildVersion(ctx, values["ref"])
	if err != nil {
		return err
	}
	fmt.Println(version)
	return nil
}

// runHostMigrations applies pending host migrations from --source to
// --data-dir through --version.
func runHostMigrations(ctx context.Context, args []string) error {
	parsed, err := parseArguments(args, argumentSpec{values: []string{"source", "data-dir", "version"}, flags: []string{"offline"}}, 2)
	if err != nil {
		return err
	}
	if err := requireValues(parsed, "source", "data-dir", "version"); err != nil {
		return err
	}
	return migration.Host{Runner: host.Exec{}}.Run(ctx, parsed.values["source"], parsed.values["data-dir"], parsed.values["version"], parsed.flags["offline"])
}

// runCheckStorage fails when --binary cannot read the conversation store in
// --data-dir.
func runCheckStorage(ctx context.Context, args []string) error {
	values, err := requiredValues(args, []string{"binary", "data-dir"}, nil)
	if err != nil {
		return err
	}
	return conversations().CheckCompatibility(ctx, values["binary"], values["data-dir"])
}

// runMigrateConversations migrates the conversation store with chat paused.
func runMigrateConversations(ctx context.Context, args []string) error {
	values, err := requiredValues(args, []string{"binary", "data-dir", "service", "source", "version"}, nil)
	if err != nil {
		return err
	}
	return conversations().Migrate(ctx, values["binary"], values["data-dir"], values["service"], values["source"], values["version"])
}

// runRollbackSafe exits 0 when --previous can read what --candidate wrote to
// --data-dir, and prints why not otherwise.
func runRollbackSafe(ctx context.Context, args []string) error {
	values, err := requiredValues(args, []string{"candidate", "previous", "data-dir"}, nil)
	if err != nil {
		return err
	}
	return conversations().RollbackSafe(ctx, values["candidate"], values["previous"], values["data-dir"])
}

// runClearUpgradePage removes the public page Caddy serves during restarts.
func runClearUpgradePage(_ context.Context, args []string) error {
	if _, err := requiredValues(args, nil, nil); err != nil {
		return err
	}
	return conversations().ClearUpgradePage()
}

// conversations is the real conversation-storage migrator.
func conversations() migration.Conversations {
	store := migration.NewConversations(host.Exec{}, host.Stdio())
	store.UpgradePageDir = envOr(migration.DefaultUpgradePageDir, "FUTRX_UPGRADE_PAGE_DIR")
	return store
}

// requiredValues parses --name=value options, requiring every name in
// required and allowing those in optional.
func requiredValues(args, required, optional []string) (map[string]string, error) {
	parsed, err := parseArguments(args, argumentSpec{values: append(append([]string(nil), required...), optional...)}, 2)
	if err != nil {
		return nil, err
	}
	if err := requireValues(parsed, required...); err != nil {
		return nil, err
	}
	return parsed.values, nil
}

// requireValues fails when an option in names is missing or positional
// arguments were given.
func requireValues(parsed arguments, names ...string) error {
	if len(parsed.positional) > 0 {
		fmt.Fprintf(os.Stderr, "unexpected argument: %s\n", parsed.positional[0])
		return exitStatus(2)
	}
	for _, name := range names {
		if _, ok := parsed.values[name]; !ok {
			fmt.Fprintf(os.Stderr, "--%s is required\n", name)
			return exitStatus(2)
		}
	}
	return nil
}
