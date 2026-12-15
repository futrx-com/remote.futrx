package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
)

// hostScript runs one host.sh as root on the server with the given extra
// environment.
type hostScript func(ctx context.Context, script string, env []string) error

// HostRunner applies host.sh scripts once per server, in release order. They
// run from the infrastructure updater before the new application starts, so a
// script can prepare state the new release expects to find on its first boot.
type HostRunner struct {
	run        hostScript
	dataDir    string
	receiptDir string
	migrations []migration
}

// newHostRunner selects host scripts through targetVersion. An empty target
// selects every script in this build, which is what an untagged QA or
// development checkout needs: its binary already contains every change the
// scripts prepare for.
func newHostRunner(run hostScript, targetVersion, dataDir string, offline bool) (*HostRunner, error) {
	var target coreversion.Release
	if targetVersion != "" {
		var ok bool
		if target, ok = coreversion.ParseRelease(targetVersion); !ok {
			return nil, fmt.Errorf("invalid migration target release %q", targetVersion)
		}
	}
	if dataDir == "" {
		return nil, errors.New("host migrations require an application data directory")
	}
	migrations, err := catalog(releases, target)
	if err != nil {
		return nil, err
	}
	migrations = slices.DeleteFunc(migrations, func(m migration) bool { return m.host == "" || m.offline != offline })
	return &HostRunner{run, dataDir, filepath.Join(dataDir, "host-migrations"), migrations}, nil
}

// Apply runs every pending host script. Scripts must be retry-safe and must
// leave a fresh installation unchanged: neither case is distinguished here.
func (r *HostRunner) Apply(ctx context.Context) error {
	if len(r.migrations) == 0 {
		return nil
	}
	if err := os.MkdirAll(r.receiptDir, 0700); err != nil {
		return err
	}
	lock, err := os.Open(r.receiptDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock host migrations: %w", err)
	}
	for _, m := range r.migrations {
		receipt := filepath.Join(r.receiptDir, m.id+".done")
		if _, err := os.Stat(receipt); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := r.run(ctx, m.host, []string{"DATA_DIR=" + r.dataDir}); err != nil {
			return fmt.Errorf("host migration %s (%s): %w", m.id, m.release.String(), err)
		}
		if err := os.WriteFile(receipt, nil, 0600); err != nil {
			return fmt.Errorf("record host migration %s: %w", m.id, err)
		}
	}
	return nil
}

// runHostScript streams the script's output into the updater's log.
func runHostScript(ctx context.Context, script string, env []string) error {
	cmd := exec.CommandContext(ctx, "sh", "-eu", "-s")
	cmd.Stdin = strings.NewReader(script)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
