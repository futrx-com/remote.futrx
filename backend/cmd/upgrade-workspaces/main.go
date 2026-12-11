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
	"path/filepath"
	"syscall"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/config"
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/builtin"
	containerapps "github.com/futrx-com/remote.futrx.com/internal/integration/containers/applications"
	"github.com/futrx-com/remote.futrx.com/internal/integration/lxc"
	serviceapps "github.com/futrx-com/remote.futrx.com/internal/service/applications"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
	"github.com/futrx-com/remote.futrx.com/internal/stores/fileproject"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "show the project upgrade plan without changing containers")
	includeBusy := flag.Bool("include-busy", false, "stop and replace containers with active agent processes")
	progressFile := flag.String("progress-file", "", "atomically publish structured workspace-upgrade progress")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: upgrade-workspaces [flags] [-- command [args...]]")
		fmt.Fprintln(flag.CommandLine.Output(), "The optional command runs for each upgraded workspace before app restoration and receives --project-id, --container and --created-release.")
		flag.PrintDefaults()
	}
	flag.Parse()

	cfg := config.Load()
	storeSet, err := newWorkspaceStores(cfg.DataDir, fileproject.WorkspaceRoot)
	if err != nil {
		log.Fatalf("init stores: %v", err)
	}
	lxcClient := lxc.New()
	harnessModules, err := harnessbuiltin.NewCatalog(coreconfig.LoadHost())
	if err != nil {
		log.Fatalf("configure agent modules: %v", err)
	}
	// Recycling replaces the container. Restore every running project app from
	// the same catalog as the server, including its stored application packages.
	packages, err := containerapps.NewPackageStore(filepath.Join(cfg.DataDir, "app-packages"))
	if err != nil {
		log.Fatalf("open application packages: %v", err)
	}
	registry, err := containerapps.NewRegistry(containerapps.EmbeddedCatalog(), packages)
	if err != nil {
		log.Fatalf("load application catalog: %v", err)
	}
	containerStack := config.NewContainerStack(lxcClient, harnessModules.Profiles(), config.ContainerStackOptions{
		AppRegistry: registry, DataDir: cfg.DataDir,
	})
	projects := serviceproject.New(
		storeSet.Projects,
		containerStack.ProjectDependencies(),
		storeSet.ProjectSecrets,
		storeSet.ProjectAccess,
	)
	apps := serviceapps.New(registry, storeSet.Applications, containerStack.AppInstaller, nil, containerStack.AppPorts)

	progress := newProgressWriter(*progressFile)
	upgraded, skipped, setupFailed, failed, err := upgradeAll(
		context.Background(),
		projects,
		containerStack.Lifecycle,
		*dryRun,
		*includeBusy,
		progress,
		workspaceHook(flag.Args()),
		apps.RestoreProject,
	)
	if err != nil {
		log.Fatalf("upgrade workspaces: %v", err)
	}

	fmt.Printf("workspace upgrade: %d upgraded, %d busy skipped, %d need setup repair, %d failed\n", upgraded, skipped, setupFailed, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// workspaceHook runs the command selected by infra with the upgraded project's identity.
func workspaceHook(command []string) func(context.Context, serviceproject.Meta) error {
	if len(command) == 0 {
		return nil
	}
	return func(ctx context.Context, project serviceproject.Meta) error {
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
// base image, applying the dry-run and include-busy policy per project. It
// logs one outcome line per project as it goes and returns the tallies main
// reports.
func upgradeAll(
	ctx context.Context,
	projects *serviceproject.Service,
	lifecycle serviceproject.ContainerLifecycle,
	dryRun, includeBusy bool,
	progress progressWriter,
	migrate func(context.Context, serviceproject.Meta) error,
	restoreProject func(context.Context, string) error,
) (upgraded, skipped, setupFailed, failed int, err error) {
	// This root-run maintenance command has no authenticated user. Upgrade is
	// guarded by projects.controls.manage, so act as the explicit system actor.
	ctx = rbac.ContextWithSystemActor(ctx)
	metas, err := projects.List(ctx)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	var setupFailures []string
	total := len(metas)
	if err := progress.write(0, total, "", "Preparing workspace migration"); err != nil {
		log.Printf("progress: %v", err)
	}

	for index, meta := range metas {
		if err := ctx.Err(); err != nil {
			return upgraded, skipped, setupFailed, failed, err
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
		if state != serviceproject.ContainerStateMissing {
			busy, err = lifecycle.Busy(workspaceCtx, meta.ContainerName)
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
		if dryRun {
			cancel()
			upgraded++
			action := "replace"
			if state == serviceproject.ContainerStateMissing {
				action = "create"
			}
			log.Printf("PLAN %s: %s and validate container", meta.Slug, action)
			continue
		}

		updated, upgradeErr := projects.Upgrade(workspaceCtx, meta.ID, includeBusy)
		if err := upgradeErr; err != nil {
			if errors.Is(err, serviceproject.ErrProjectBusy) {
				cancel()
				skipped++
				log.Printf("SKIP %s: active agent process", meta.Slug)
				continue
			}
			if !errors.Is(err, serviceproject.ErrSetupFailed) || updated.Status != serviceproject.StatusError || workspaceCtx.Err() != nil {
				cancel()
				failed++
				log.Printf("FAIL %s: %v", meta.Slug, err)
				continue
			}
			// Only a confirmed script failure is recoverable. A project script
			// may also have stopped its container; that is not a healthy upgrade.
			state, stateErr := lifecycle.State(workspaceCtx, meta.ContainerName)
			if stateErr != nil || state != serviceproject.ContainerStateRunning {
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

	summary := fmt.Sprintf("Workspace migration complete: %d upgraded, %d busy skipped, %d need setup repair, %d failed", upgraded, skipped, setupFailed, failed)
	if err := progress.write(total, total, "", summary, setupFailures...); err != nil {
		log.Printf("progress: %v", err)
	}
	return upgraded, skipped, setupFailed, failed, nil
}
