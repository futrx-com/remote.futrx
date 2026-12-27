// upgrade-workspaces replaces project containers through the application's Go
// lifecycle. It is invoked after the new base image is published; shell code
// never deletes LXC instances directly.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/internal/containerstack"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	containerimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/builtin"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

const (
	busyGrace = 30 * time.Second
	busyPoll  = 2 * time.Second
)

func main() {
	dryRun := flag.Bool("dry-run", false, "show the project upgrade plan without changing containers")
	includeBusy := flag.Bool("include-busy", false, "stop and replace containers with active agent processes")
	outdatedOnly := flag.Bool("outdated-only", false, "keep containers launched from the current base image recipe")
	progressFile := flag.String("progress-file", "", "atomically publish structured workspace-upgrade progress")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: upgrade-workspaces [flags] [-- command [args...]]")
		fmt.Fprintln(flag.CommandLine.Output(), "The optional command runs for each upgraded workspace before app restoration and receives --project-id, --container and --created-release.")
		flag.PrintDefaults()
	}
	flag.Parse()

	cfg := coreconfig.LoadServer()
	lxcClient := corelxd.New()
	harnessModules, err := harnessbuiltin.NewCatalog(coreconfig.LoadHost())
	if err != nil {
		log.Fatalf("configure agent modules: %v", err)
	}
	containerStack := containerstack.New(lxcClient, harnessModules.Profiles(), containerstack.Options{LaunchTimeout: cfg.ContainerLaunchTimeout})
	services, err := openWorkspaceServices(cfg.DataDir, project.WorkspaceRoot, lxcClient, containerStack.ProjectDependencies())
	if err != nil {
		log.Fatalf("init services: %v", err)
	}

	var current func(context.Context, project.Meta) bool
	if *outdatedOnly {
		current = launchedFrom(lxcClient, containerimage.Fingerprint())
	}
	progress := newProgressWriter(*progressFile)
	upgraded, kept, skipped, setupFailed, failed, err := upgradeAll(
		context.Background(),
		services.Projects,
		containerStack.Lifecycle,
		*dryRun,
		*includeBusy,
		progress,
		current,
		workspaceHook(flag.Args()),
		services.Applications.RestoreProject,
	)
	if err != nil {
		log.Fatalf("upgrade workspaces: %v", err)
	}

	fmt.Printf("workspace upgrade: %d upgraded, %d already current, %d busy skipped, %d need setup repair, %d failed\n", upgraded, kept, skipped, setupFailed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// launchedFrom reports whether a project's container was launched from the image
// recipe with fingerprint. A container without one predates fingerprints.
func launchedFrom(lxc corelxd.Runner, fingerprint string) func(context.Context, project.Meta) bool {
	return func(ctx context.Context, meta project.Meta) bool {
		out, err := lxc.Run(ctx, "config", "get", meta.ContainerName, containerimage.ContainerFingerprintKey)
		return err == nil && strings.TrimSpace(out) == fingerprint
	}
}

// staysBusy reports whether the container is still busy after busyGrace. Remote
// checks each project's apps when it starts, which looks like an agent run, and
// an update that kept the base image gets here seconds after that restart.
func staysBusy(ctx context.Context, lifecycle projectservice.ContainerLifecycle, container string) (bool, error) {
	deadline := time.Now().Add(busyGrace)
	for {
		busy, err := lifecycle.Busy(ctx, container)
		if err != nil || !busy || !time.Now().Before(deadline) {
			return busy, err
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(busyPoll):
		}
	}
}

// workspaceHook runs the command selected by infra with the upgraded project's identity.
func workspaceHook(command []string) func(context.Context, project.Meta) error {
	if len(command) == 0 {
		return nil
	}
	return func(ctx context.Context, project project.Meta) error {
		args := append([]string{}, command[1:]...)
		args = append(args, "--project-id="+string(project.ID), "--container="+project.ContainerName, "--created-release="+project.CreatedRelease)
		cmd := exec.CommandContext(ctx, command[0], args...)
		// Let the migration process cancel its active LXC command before exiting.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 5 * time.Second
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
}

// upgradeAll walks every project and replaces its container onto the current
// base image, applying the dry-run and include-busy policy per project. A
// healthy project whose container is current is kept and only migrated; a nil
// current keeps none. It logs one outcome line per project as it goes and
// returns the tallies main reports.
func upgradeAll(
	ctx context.Context,
	projects *projectservice.Service,
	lifecycle projectservice.ContainerLifecycle,
	dryRun, includeBusy bool,
	progress progressWriter,
	current func(context.Context, project.Meta) bool,
	migrate func(context.Context, project.Meta) error,
	restoreProject func(context.Context, string) error,
) (upgraded, kept, skipped, setupFailed, failed int, err error) {
	// This root-run maintenance command has no authenticated user. Upgrade is
	// guarded by projects.controls.manage, so act as the explicit system actor.
	ctx = rbac.ContextWithSystemActor(ctx)
	metas, err := projects.List(ctx)
	if err != nil {
		return 0, 0, 0, 0, 0, err
	}
	var setupFailures []string
	total := len(metas)
	if err := progress.write(0, total, "", "Preparing workspace migration"); err != nil {
		log.Printf("progress: %v", err)
	}

	for index, meta := range metas {
		if err := ctx.Err(); err != nil {
			return upgraded, kept, skipped, setupFailed, failed, err
		}
		// Budget each workspace independently: setup and app restoration for
		// earlier projects must not consume the next project's migration time.
		workspaceCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		message := fmt.Sprintf("Recycling workspace %d of %d", index+1, total)
		if err := progress.write(index, total, meta.Slug, message, setupFailures...); err != nil {
			log.Printf("progress: %v", err)
		}
		state, stateErr := lifecycle.State(workspaceCtx, meta.ContainerName)
		if stateErr != nil {
			cancel()
			failed++
			log.Printf("FAIL %s: inspect container: %v", meta.Slug, stateErr)
			continue
		}
		busy := false
		if state != project.ContainerStateMissing {
			busy, err = staysBusy(workspaceCtx, lifecycle, meta.ContainerName)
			if err != nil {
				cancel()
				failed++
				log.Printf("FAIL %s: inspect activity: %v", meta.Slug, err)
				continue
			}
		}
		if busy && !includeBusy {
			cancel()
			skipped++
			log.Printf("SKIP %s: active agent process", meta.Slug)
			continue
		}
		// A project in error may have failed halfway through a replacement.
		if current != nil && state != project.ContainerStateMissing && meta.Status != project.StatusError && current(workspaceCtx, meta) {
			var migrateErr error
			if migrate != nil && !dryRun {
				migrateErr = migrate(workspaceCtx, meta)
			}
			cancel()
			if migrateErr != nil {
				failed++
				log.Printf("FAIL %s: workspace migration: %v", meta.Slug, migrateErr)
				continue
			}
			kept++
			log.Printf("KEEP %s: container already uses the current base image", meta.Slug)
			continue
		}
		if dryRun {
			cancel()
			upgraded++
			action := "replace"
			if state == project.ContainerStateMissing {
				action = "create"
			}
			log.Printf("PLAN %s: %s and validate container", meta.Slug, action)
			continue
		}

		updated, upgradeErr := projects.Upgrade(workspaceCtx, meta.ID, includeBusy)
		if err := upgradeErr; err != nil {
			if errors.Is(err, project.ErrProjectBusy) {
				cancel()
				skipped++
				log.Printf("SKIP %s: active agent process", meta.Slug)
				continue
			}
			if !errors.Is(err, project.ErrSetupFailed) || updated.Status != project.StatusError || workspaceCtx.Err() != nil {
				cancel()
				failed++
				log.Printf("FAIL %s: %v", meta.Slug, err)
				continue
			}
			// Only a confirmed script failure is recoverable. A project script
			// may also have stopped its container; that is not a healthy upgrade.
			state, stateErr := lifecycle.State(workspaceCtx, meta.ContainerName)
			if stateErr != nil || state != project.ContainerStateRunning {
				cancel()
				failed++
				log.Printf("FAIL %s: container after setup failure: state=%s, error=%v; %v", meta.Slug, state, stateErr, err)
				continue
			}
			setupFailed++
			setupFailures = append(setupFailures, meta.Slug)
			log.Printf("WARN %s: container upgraded; project setup needs repair: %v", meta.Slug, err)
		}
		if migrate != nil {
			if err := migrate(workspaceCtx, updated); err != nil {
				cancel()
				failed++
				log.Printf("FAIL %s: workspace migration: %v", meta.Slug, err)
				continue
			}
		}
		if upgradeErr == nil {
			if err := restoreProject(workspaceCtx, string(meta.ID)); err != nil {
				cancel()
				failed++
				log.Printf("FAIL %s: restore applications: %v", meta.Slug, err)
				continue
			}
		}
		// A setup failure may leave application dependencies unavailable. Keep
		// their running intent intact; setup recovery restores them after the
		// repaired script passes verification.
		cancel()
		upgraded++
		if upgradeErr == nil {
			log.Printf("OK %s: persistent agent state migrated; container replaced and validated", meta.Slug)
		}
		if err := progress.write(index+1, total, "", message, setupFailures...); err != nil {
			log.Printf("progress: %v", err)
		}
	}

	summary := fmt.Sprintf("Workspace migration complete: %d upgraded, %d already current, %d busy skipped, %d need setup repair, %d failed", upgraded, kept, skipped, setupFailed, failed)
	if err := progress.write(total, total, "", summary, setupFailures...); err != nil {
		log.Printf("progress: %v", err)
	}
	return upgraded, kept, skipped, setupFailed, failed, nil
}
