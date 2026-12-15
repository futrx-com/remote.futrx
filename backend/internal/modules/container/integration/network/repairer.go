// Package network repairs project-container connectivity.
package network

import (
	"context"
	"fmt"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
)

// Repairer owns safe container network recovery. Under host load,
// in-container systemd-networkd can hit rtnl timeouts, mark eth0 failed and
// flush its DHCP address + routes without ever retrying — leaving a RUNNING
// container with IPv6 link-local only, so agents die with "Network
// unreachable (os error 101)". A host-side sweep (lxc-ipv4-heal.timer) catches
// this within a minute; Repair backs it and is exposed in the workspace info
// UI.
type Repairer struct {
	runner corelxd.Runner
}

// NewRepairer returns a network repairer backed by runner.
func NewRepairer(runner corelxd.Runner) *Repairer {
	return &Repairer{runner: runner}
}

// Repair re-runs eth0 configuration (DHCP) inside the container.
// Safe on a healthy container: reconfigure just refreshes the same lease.
func (r *Repairer) Repair(ctx context.Context, containerName string) error {
	if !r.runner.Available() {
		return corelxd.ErrUnavailable
	}
	if out, err := corelxd.RunWithTimeout(ctx, r.runner, queryTimeout, "exec", containerName, "--", "networkctl", "reconfigure", "eth0"); err != nil {
		return fmt.Errorf("networkctl reconfigure eth0: %w; output: %s", err, out)
	}
	return nil
}
