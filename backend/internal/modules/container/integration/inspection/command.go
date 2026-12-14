package inspection

import (
	"context"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
)

// quickCommandRunner applies the short diagnostic timeout shared by every
// best-effort inspection source.
type quickCommandRunner struct {
	runner  corelxd.Runner
	timeout time.Duration
}

// run executes one LXD command bounded by the runner's diagnostic timeout and
// returns its output.
func (r *quickCommandRunner) run(parent context.Context, args ...string) (string, error) {
	return corelxd.RunWithTimeout(parent, r.runner, r.timeout, args...)
}
