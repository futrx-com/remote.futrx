package systemd

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Unit is one systemd unit, driven through systemctl. Every verb returns
// systemctl's error so callers decide whether a failure matters; the
// predicates (IsActive, IsEnabled, Exists) only report success.
//
// By default systemctl's output streams to the console. A Quiet unit captures
// it instead, for the calls whose output an operator should not see (probes
// and best-effort steps such as enabling Caddy).
type Unit struct {
	// Name is the unit, such as "caddy" or "remote.futrx.service".
	Name string
	// Runner starts systemctl.
	Runner host.Runner
	// Quiet captures systemctl's output instead of streaming it.
	Quiet bool
}

// NewUnit returns the unit name, run through r with its output streamed.
func NewUnit(r host.Runner, name string) Unit {
	return Unit{Name: name, Runner: r}
}

// Quietly returns the unit with systemctl's output captured.
func (u Unit) Quietly() Unit {
	u.Quiet = true
	return u
}

// Start starts the unit.
func (u Unit) Start(ctx context.Context) error {
	return u.systemctl(ctx, "start", u.Name)
}

// Stop stops the unit.
func (u Unit) Stop(ctx context.Context) error {
	return u.systemctl(ctx, "stop", u.Name)
}

// Restart restarts the unit, starting it when it is not running.
func (u Unit) Restart(ctx context.Context) error {
	return u.systemctl(ctx, "restart", u.Name)
}

// Reload asks the running unit to reload its configuration.
func (u Unit) Reload(ctx context.Context) error {
	return u.systemctl(ctx, "reload", u.Name)
}

// ReloadOrRestart reloads the unit when it supports that and restarts it
// otherwise.
func (u Unit) ReloadOrRestart(ctx context.Context) error {
	return u.systemctl(ctx, "reload-or-restart", u.Name)
}

// Enable enables the unit at boot without starting it.
func (u Unit) Enable(ctx context.Context) error {
	return u.systemctl(ctx, "enable", u.Name)
}

// EnableNow enables the unit at boot and starts it.
func (u Unit) EnableNow(ctx context.Context) error {
	return u.systemctl(ctx, "enable", "--now", u.Name)
}

// Disable disables the unit at boot without stopping it.
func (u Unit) Disable(ctx context.Context) error {
	return u.systemctl(ctx, "disable", u.Name)
}

// DisableNow disables the unit at boot and stops it.
func (u Unit) DisableNow(ctx context.Context) error {
	return u.systemctl(ctx, "disable", "--now", u.Name)
}

// IsActive reports whether the unit is running.
func (u Unit) IsActive(ctx context.Context) bool {
	return u.probe(ctx, "is-active", "--quiet", u.Name)
}

// IsEnabled reports whether the unit is enabled at boot.
func (u Unit) IsEnabled(ctx context.Context) bool {
	return u.probe(ctx, "is-enabled", "--quiet", u.Name)
}

// Exists reports whether systemd knows the unit (`systemctl cat` succeeds),
// whether or not it is enabled or running.
func (u Unit) Exists(ctx context.Context) bool {
	return u.probe(ctx, "cat", u.Name)
}

// systemctl runs systemctl with args, streamed or captured as the unit says.
func (u Unit) systemctl(ctx context.Context, args ...string) error {
	command := host.Cmd("systemctl", args...)
	if u.Quiet {
		_, err := u.Runner.Output(ctx, command)
		return err
	}
	return u.Runner.Run(ctx, command)
}

// probe runs systemctl with its output captured and reports whether it
// succeeded.
func (u Unit) probe(ctx context.Context, args ...string) bool {
	_, err := u.Runner.Output(ctx, host.Cmd("systemctl", args...))
	return err == nil
}

// DaemonReload makes systemd re-read its unit files, with systemctl's output
// streamed.
func DaemonReload(ctx context.Context, r host.Runner) error {
	return r.Run(ctx, host.Cmd("systemctl", "daemon-reload"))
}
