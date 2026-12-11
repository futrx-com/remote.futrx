package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/containers/command"
)

type Runner struct {
	container  command.Runner
	receiptDir string
	migrations []migration
}

// New selects the migrations shipped through the requested release. The receipt
// root lives in application data, outside all project-controlled bind mounts.
func newRunner(container command.Runner, targetVersion, dataDir string) (*Runner, error) {
	target, ok := coreversion.ParseRelease(targetVersion)
	if !ok {
		return nil, fmt.Errorf("invalid migration target release %q", targetVersion)
	}
	if dataDir == "" {
		return nil, errors.New("workspace migrations require an application data directory")
	}
	migrations, err := catalog(releases, target)
	if err != nil {
		return nil, err
	}
	migrations = slices.DeleteFunc(migrations, func(m migration) bool { return m.script == "" })
	return &Runner{container, filepath.Join(dataDir, "workspace-migrations"), migrations}, nil
}

// Apply runs pending scripts in order. A project created by a release already
// starts with that release's layout. Older records have no creation release and
// rely on the scripts' handling of already-clean installations.
func (r *Runner) Apply(ctx context.Context, projectID, containerName, createdVersion string) error {
	if !projectservice.ValidID(projectservice.ID(projectID)) {
		return fmt.Errorf("invalid migration project ID %q", projectID)
	}
	pending := r.migrations
	if createdVersion != "" {
		created, ok := coreversion.ParseRelease(createdVersion)
		if !ok {
			return fmt.Errorf("invalid project creation release %q", createdVersion)
		}
		for len(pending) > 0 && pending[0].release.Compare(created) <= 0 {
			pending = pending[1:]
		}
	}
	if len(pending) == 0 {
		return nil
	}
	dir := filepath.Join(r.receiptDir, projectID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// The directory itself is a stable lock across updater processes. A process
	// exit releases the lock even if it dies before writing a receipt.
	lock, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock workspace migrations for %s: %w", projectID, err)
	}
	for _, m := range pending {
		receipt := filepath.Join(dir, m.id+".done")
		if _, err := os.Stat(receipt); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// Scripts must be retry-safe: a process can exit after the script
		// succeeds but before the host records that fact.
		out, err := r.container.RunStdin(ctx, strings.NewReader(m.script),
			"exec", containerName, "--", "env", "HOME=/root", "sh", "-eu", "-s")
		if err != nil {
			return fmt.Errorf("migration %s (%s): %w: %s", m.id, m.release.String(), err, strings.TrimSpace(out))
		}
		if err := os.WriteFile(receipt, nil, 0600); err != nil {
			return fmt.Errorf("record migration %s: %w", m.id, err)
		}
	}
	return nil
}
