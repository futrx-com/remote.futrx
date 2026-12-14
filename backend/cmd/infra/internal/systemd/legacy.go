// Package systemd manages the Remote service's systemd surroundings: the
// pre-rename legacy service, root's linger setting, and the remote launcher.
package systemd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Legacy is the pre-rename service (remote.futrx.dev.service) paused while
// the canonical service takes over. PrepareLegacy records what it found, so
// Rollback can restore exactly that and Complete can remove it for good. A
// nil Legacy, or one for a host without the legacy service, does nothing.
type Legacy struct {
	runner     host.Runner
	out        io.Writer
	service    string
	unitPath   string
	present    bool
	wasActive  bool
	wasEnabled bool
	remove     func(string) error
}

// PrepareLegacy stops and disables the legacy service if it exists. When it
// cannot be disabled, it is re-enabled and restarted as it was. Progress goes
// to out; failures are returned.
func PrepareLegacy(ctx context.Context, r host.Runner, out io.Writer, service, unitPath string) (*Legacy, error) {
	l := &Legacy{runner: r, out: out, service: service, unitPath: unitPath, remove: os.Remove}
	if l.systemctlQuiet(ctx, "is-active", "--quiet", service) {
		l.present, l.wasActive = true, true
	}
	if l.systemctlQuiet(ctx, "is-enabled", "--quiet", service) {
		l.present, l.wasEnabled = true, true
	}
	if host.Exists(unitPath) {
		l.present = true
	}
	if !l.present {
		return l, nil
	}

	fmt.Fprintf(out, "==> Pausing legacy service %s\n", service)
	if l.wasActive {
		if err := l.systemctl(ctx, "stop", service); err != nil {
			return l, fmt.Errorf("could not stop legacy service %s", service)
		}
	}
	if l.wasEnabled {
		if err := l.systemctl(ctx, "disable", service); err != nil {
			failures := []error{fmt.Errorf("could not disable legacy service %s; restoring its prior state", service)}
			if err := l.systemctl(ctx, "enable", service); err != nil {
				failures = append(failures, fmt.Errorf("could not re-enable legacy service %s", service))
			}
			if l.wasActive {
				if err := l.systemctl(ctx, "start", service); err != nil {
					failures = append(failures, fmt.Errorf("could not restart legacy service %s", service))
				}
			}
			return l, errors.Join(failures...)
		}
	}
	return l, nil
}

// Present reports whether the host had the legacy service.
func (l *Legacy) Present() bool {
	return l != nil && l.present
}

// Rollback stops and disables canonicalService and restores the legacy
// service to the state PrepareLegacy found. It attempts every step and
// returns all failures.
func (l *Legacy) Rollback(ctx context.Context, canonicalService string) error {
	if !l.Present() {
		return nil
	}
	fmt.Fprintf(l.out, "==> Restoring legacy service %s\n", l.service)
	var failures []error
	if !l.systemctlQuiet(ctx, "disable", "--now", canonicalService) {
		failures = append(failures, fmt.Errorf("could not stop and disable replacement service %s", canonicalService))
	}
	if err := l.systemctl(ctx, "daemon-reload"); err != nil {
		failures = append(failures, fmt.Errorf("could not reload systemd before restoring %s", l.service))
	}
	if l.wasEnabled {
		if err := l.systemctl(ctx, "enable", l.service); err != nil {
			failures = append(failures, fmt.Errorf("could not re-enable legacy service %s", l.service))
		}
	}
	if l.wasActive {
		if err := l.systemctl(ctx, "start", l.service); err != nil {
			failures = append(failures, fmt.Errorf("could not restart legacy service %s", l.service))
		}
	}
	return errors.Join(failures...)
}

// Complete stops and disables the legacy service for good, removes its unit
// file, and reloads systemd.
func (l *Legacy) Complete(ctx context.Context) error {
	if !l.Present() {
		return nil
	}
	if !l.systemctlQuiet(ctx, "disable", "--now", l.service) {
		return fmt.Errorf("could not stop and disable legacy service %s", l.service)
	}
	if host.Exists(l.unitPath) {
		if err := l.remove(l.unitPath); err != nil {
			return fmt.Errorf("could not remove legacy unit %s", l.unitPath)
		}
	}
	if err := l.systemctl(ctx, "daemon-reload"); err != nil {
		return fmt.Errorf("could not reload systemd after removing %s", l.service)
	}
	fmt.Fprintf(l.out, "==> Removed legacy service %s\n", l.service)
	return nil
}

// systemctl runs systemctl with its output streamed.
func (l *Legacy) systemctl(ctx context.Context, args ...string) error {
	return l.runner.Run(ctx, host.Cmd("systemctl", args...))
}

// systemctlQuiet runs systemctl with its output discarded and reports
// whether it succeeded.
func (l *Legacy) systemctlQuiet(ctx context.Context, args ...string) bool {
	_, err := l.runner.Output(ctx, host.Cmd("systemctl", args...))
	return err == nil
}
