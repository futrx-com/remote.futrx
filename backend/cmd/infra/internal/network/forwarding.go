// Package network converges the host networking project containers depend
// on: IPv4 forwarding through a restricted FORWARD chain, the bridge DNS
// record that pins the API hostname, public DNS checks, and the IPv4 lease
// self-heal.
package network

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// Forwarding accepts forwarded container traffic through a restricted FORWARD
// chain.
//
// Docker sets `iptables -P FORWARD DROP` and adds ACCEPT rules only for its
// own bridges. LXD's masquerade rule for the container subnet still exists,
// but forwarded packets are dropped before they reach it, so containers get no
// IPv4 egress. Docker leaves ip6tables untouched, which makes the breakage
// nearly invisible until a build needs an IPv4-only host.
//
// The ACCEPT rules go in DOCKER-USER when Docker owns the ruleset: it is the
// chain Docker documents as user-owned, preserves across restarts, and
// evaluates before its own rules.
type Forwarding struct {
	// Runner runs iptables.
	Runner host.Runner
}

// Chain returns the chain the ACCEPT rules belong in: DOCKER-USER when Docker
// manages the firewall, otherwise FORWARD.
func (f Forwarding) Chain(ctx context.Context) string {
	if f.dockerUserExists(ctx) {
		return "DOCKER-USER"
	}
	return "FORWARD"
}

// Needed reports whether the FORWARD path is restricted today, or Docker is
// present and could restrict it on its next start.
func (f Forwarding) Needed(ctx context.Context) bool {
	return f.policyIsDrop(ctx) || f.dockerUserExists(ctx)
}

// Ensure idempotently accepts forwarded traffic to and from bridge. It returns
// one "CHAIN -i|-o BRIDGE" entry per rule actually added and nothing when the
// rules are already in place, so callers can report only real changes. It
// fails when bridge is empty or a needed rule could not be added.
func (f Forwarding) Ensure(ctx context.Context, bridge string) ([]string, error) {
	if bridge == "" {
		return nil, errors.New("container forwarding needs a bridge name")
	}
	chain := f.Chain(ctx)
	var added []string
	var failed []string
	for _, direction := range []string{"-i", "-o"} {
		if _, err := f.Runner.Output(ctx, host.Cmd("iptables", "-C", chain, direction, bridge, "-j", "ACCEPT")); err == nil {
			continue
		}
		if _, err := f.Runner.Output(ctx, host.Cmd("iptables", "-I", chain, direction, bridge, "-j", "ACCEPT")); err != nil {
			failed = append(failed, direction)
			continue
		}
		added = append(added, fmt.Sprintf("%s %s %s", chain, direction, bridge))
	}
	if len(failed) > 0 {
		return added, fmt.Errorf("could not add %s %s rule for %s", chain, strings.Join(failed, " and "), bridge)
	}
	return added, nil
}

// Apply is the boot-time entry point: it adds the rules only when something
// restricts the FORWARD path, so the unit can be installed unconditionally.
func (f Forwarding) Apply(ctx context.Context, bridge string) error {
	if !f.Needed(ctx) {
		return nil
	}
	_, err := f.Ensure(ctx, bridge)
	return err
}

// policyIsDrop reports whether the FORWARD chain's default policy is DROP.
func (f Forwarding) policyIsDrop(ctx context.Context) bool {
	out, err := f.Runner.Output(ctx, host.Cmd("iptables", "-S", "FORWARD"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "-P FORWARD DROP") {
			return true
		}
	}
	return false
}

// dockerUserExists reports whether Docker's DOCKER-USER chain exists.
func (f Forwarding) dockerUserExists(ctx context.Context) bool {
	_, err := f.Runner.Output(ctx, host.Cmd("iptables", "-S", "DOCKER-USER"))
	return err == nil
}
