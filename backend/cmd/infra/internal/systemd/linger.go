package systemd

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// EnableRootLinger keeps root's user manager alive after logout. Snap's lxc
// client can attach to that manager during an SSH session, so in-flight lxc
// init calls survive the operator logging out. Failure only warns.
func EnableRootLinger(ctx context.Context, r host.Runner, console host.Console) {
	if _, err := r.LookPath("loginctl"); err != nil {
		console.Warn("loginctl is unavailable; could not enable root linger for LXD commands.")
		return
	}
	if err := r.Run(ctx, host.Cmd("loginctl", "enable-linger", "root")); err != nil {
		console.Warn("Could not enable root linger; SSH logout may interrupt LXD commands.")
	}
}
