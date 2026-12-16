package network

import (
	"context"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// BridgeIPv4 returns the bridge's IPv4 address without its prefix length, or
// "" when it cannot be read.
func BridgeIPv4(ctx context.Context, r host.Runner, bridge string) string {
	out, err := r.Output(ctx, host.Cmd("lxc", "network", "get", bridge, "ipv4.address"))
	if err != nil {
		return ""
	}
	address, _, _ := strings.Cut(strings.TrimSpace(out), "/")
	return address
}
