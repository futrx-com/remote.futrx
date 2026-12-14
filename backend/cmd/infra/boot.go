package main

import (
	"context"
	"os"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/lxd"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/network"
)

// runForwardContainers is the futrx-lxd-forward.service entry point. The
// rules do not survive a reboot and Docker reinstates its FORWARD DROP policy
// on every start, so the unit reapplies them at boot. It does nothing on hosts
// whose FORWARD path is unrestricted.
func runForwardContainers(ctx context.Context, args []string) error {
	values, err := requiredValues(args, nil, []string{"bridge"})
	if err != nil {
		return err
	}
	bridge := values["bridge"]
	if bridge == "" {
		bridge = lxd.Bridge
	}
	return network.Forwarding{Runner: host.Exec{}}.Apply(ctx, bridge)
}

// runHealContainerIPv4 is the lxc-ipv4-heal.service entry point, run every
// minute by its timer. It first re-applies the bridge's forwarding rules, as
// futrx-lxd-forward.service does at boot, so Docker installed or restarted
// after Remote cannot leave containers without IPv4 until the next reboot.
// Then, because under host load in-container systemd-networkd can hit rtnl
// timeouts, mark eth0 failed and never retry, leaving a RUNNING container
// with only IPv6 link-local addresses, it reconfigures eth0 on such
// containers. Reconfiguring eth0 is harmless on a healthy container.
func runHealContainerIPv4(ctx context.Context, args []string) error {
	if _, err := requiredValues(args, nil, nil); err != nil {
		return err
	}
	heal := network.NewIPv4Heal(host.Exec{}, os.Stdout)
	heal.Bridge = lxd.Bridge
	return heal.Run(ctx)
}
