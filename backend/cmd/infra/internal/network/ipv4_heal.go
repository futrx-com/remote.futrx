package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// IPv4Heal reconfigures eth0 on RUNNING containers that lost their IPv4
// lease.
//
// Under host load, in-container systemd-networkd can hit rtnl timeouts, mark
// eth0 failed, flush the DHCP address and default route, and never retry. The
// container stays RUNNING with IPv6 link-local only, so agent chats die with
// "Network unreachable". Reconfiguring is harmless on healthy containers; the
// boot grace avoids racing a legitimately in-flight first DHCP.
type IPv4Heal struct {
	// Runner runs lxc.
	Runner host.Runner
	// Now returns the current time.
	Now func() time.Time
	// ProcDir is where a container's init PID is found, normally /proc.
	ProcDir string
	// Grace skips containers whose init started more recently than this.
	Grace time.Duration
	// Out receives one line per reconfigured container.
	Out io.Writer
}

// ipv4HealGrace is how long a freshly started container gets for its first
// DHCP lease.
const ipv4HealGrace = 90 * time.Second

// NewIPv4Heal returns an IPv4Heal on the real /proc with a 90-second boot
// grace.
func NewIPv4Heal(r host.Runner, out io.Writer) IPv4Heal {
	return IPv4Heal{Runner: r, Now: time.Now, ProcDir: "/proc", Grace: ipv4HealGrace, Out: out}
}

// Sweep reconfigures eth0 on every RUNNING container without an IPv4
// address. One container's failure does not stop the sweep; every failure is
// returned together at the end.
func (h IPv4Heal) Sweep(ctx context.Context) error {
	listing, err := h.Runner.Output(ctx, host.Cmd("lxc", "list", "-c", "ns4", "--format", "csv"))
	if err != nil {
		return err
	}
	var failures []error
	for _, line := range strings.Split(listing, "\n") {
		line = strings.Replace(line, " (eth0)", "", 1)
		parts := strings.SplitN(line, ",", 3)
		for len(parts) < 3 {
			parts = append(parts, "")
		}
		name, state, ipv4 := parts[0], parts[1], parts[2]
		if state != "RUNNING" || ipv4 != "" {
			continue
		}
		if h.booting(ctx, name) {
			continue
		}
		fmt.Fprintf(h.Out, "container %s RUNNING with no IPv4 — reconfiguring eth0\n", name)
		if err := h.Runner.Run(ctx, host.Cmd("lxc", "exec", name, "--", "networkctl", "reconfigure", "eth0")); err != nil {
			failures = append(failures, fmt.Errorf("reconfigure %s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

// booting reports whether the container's init process started within the
// grace period.
func (h IPv4Heal) booting(ctx context.Context, name string) bool {
	info, _ := h.Runner.Output(ctx, host.Cmd("lxc", "info", name))
	pid := ""
	for _, line := range strings.Split(info, "\n") {
		if strings.HasPrefix(line, "PID:") {
			if fields := strings.Fields(line); len(fields) > 1 {
				pid = fields[1]
			}
			break
		}
	}
	if pid == "" {
		return false
	}
	stat, err := os.Stat(filepath.Join(h.ProcDir, pid))
	if err != nil || !stat.IsDir() {
		return false
	}
	return h.Now().Sub(stat.ModTime()) < h.Grace
}
