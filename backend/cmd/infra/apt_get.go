package main

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/apt"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
)

// runAptGet runs apt-get with args, refreshing package lists strictly with
// the Caddy 402 recovery. The installer puts it on PATH as apt-get while
// NodeSource's setup script runs, so that script's own refreshes recover the
// same way. It exits with apt-get's status.
func runAptGet(ctx context.Context, args []string) error {
	err := apt.New(host.Exec{}, host.Stdio()).Get(ctx, args...)
	if code := host.Exit(err); code > 0 {
		return exitStatus(code)
	}
	return err
}
