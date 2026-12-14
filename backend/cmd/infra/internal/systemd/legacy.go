// Package systemd drives systemd for the host installer: units through
// systemctl (Unit, DaemonReload), the pre-rename legacy service, root's
// linger setting, and the remote launcher. Every systemctl call in the infra
// command goes through Unit.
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
	// runner starts systemctl.
	runner host.Runner
	// out receives progress lines.
	out io.Writer
	// service is the legacy unit's name.
	service string
	// unitPath is the legacy unit file.
	unitPath string
	// present records that the host had the legacy service.
	present bool
	// wasActive records that the legacy service was running.
	wasActive bool
	// wasEnabled records that the legacy service was enabled at boot.
	wasEnabled bool
	// remove deletes a file; tests replace it.
	remove func(string) error
}

// PrepareLegacy stops and disables the legacy service if it exists. When it
// cannot be disabled, it is re-enabled and restarted as it was. Progress goes
// to out; failures are returned.
func PrepareLegacy(ctx context.Context, r host.Runner, out io.Writer, service, unitPath string) (*Legacy, error) {
	l := &Legacy{runner: r, out: out, service: service, unitPath: unitPath, remove: os.Remove}
	unit := l.unit()
	if unit.IsActive(ctx) {
		l.present, l.wasActive = true, true
	}
	if unit.IsEnabled(ctx) {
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
		if err := unit.Stop(ctx); err != nil {
			return l, fmt.Errorf("could not stop legacy service %s", service)
		}
	}
	if l.wasEnabled {
		if err := unit.Disable(ctx); err != nil {
			failures := []error{fmt.Errorf("could not disable legacy service %s; restoring its prior state", service)}
			if err := unit.Enable(ctx); err != nil {
				failures = append(failures, fmt.Errorf("could not re-enable legacy service %s", service))
			}
			if l.wasActive {
				if err := unit.Start(ctx); err != nil {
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
	if err := NewUnit(l.runner, canonicalService).Quietly().DisableNow(ctx); err != nil {
		failures = append(failures, fmt.Errorf("could not stop and disable replacement service %s", canonicalService))
	}
	if err := DaemonReload(ctx, l.runner); err != nil {
		failures = append(failures, fmt.Errorf("could not reload systemd before restoring %s", l.service))
	}
	if l.wasEnabled {
		if err := l.unit().Enable(ctx); err != nil {
			failures = append(failures, fmt.Errorf("could not re-enable legacy service %s", l.service))
		}
	}
	if l.wasActive {
		if err := l.unit().Start(ctx); err != nil {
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
	if err := l.unit().Quietly().DisableNow(ctx); err != nil {
		return fmt.Errorf("could not stop and disable legacy service %s", l.service)
	}
	if host.Exists(l.unitPath) {
		if err := l.remove(l.unitPath); err != nil {
			return fmt.Errorf("could not remove legacy unit %s", l.unitPath)
		}
	}
	if err := DaemonReload(ctx, l.runner); err != nil {
		return fmt.Errorf("could not reload systemd after removing %s", l.service)
	}
	fmt.Fprintf(l.out, "==> Removed legacy service %s\n", l.service)
	return nil
}

// unit is the legacy service, with systemctl's output streamed.
func (l *Legacy) unit() Unit {
	return NewUnit(l.runner, l.service)
}
