// Package migration runs the data migrations a release needs around a
// backend restart: the one-time host scripts from backend/cmd/migrate and the
// conversation-storage import, which runs outside startup's health deadline
// with the chat store offline.
package migration

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/gotool"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/release"
)

// Host applies one-time host migrations from
// backend/cmd/migrate/releases/*/host.sh.
type Host struct {
	// Runner builds and runs the migrate command.
	Runner host.Runner
}

// Run builds the migrate command from sourceDir and applies pending host
// scripts before the new application starts. A numeric release version
// applies scripts through that release. Any other build version ("dev" or a
// QA candidate such as "qa-0.41.1-0123456789ab") applies every host script the
// checkout contains, because its binary already has every change they prepare
// for. Receipts under dataDir/host-migrations make each script run once per
// server. offline marks a run made while the migration screen owns the port.
func (h Host) Run(ctx context.Context, sourceDir, dataDir, version string, offline bool) error {
	args := []string{"--host"}
	if offline {
		args = append(args, "--offline")
	}
	if release.Numeric(version) {
		args = append(args, "--target-version="+strings.TrimPrefix(version, "v"))
	}
	buildDir, err := os.MkdirTemp("", "remote-migrate.")
	if err != nil {
		return err
	}
	defer os.RemoveAll(buildDir)
	binary := filepath.Join(buildDir, "migrate")
	backendDir := filepath.Join(sourceDir, "backend")
	if err := gotool.NewModule(h.Runner, backendDir).Build(ctx, "./cmd/migrate", binary, gotool.BuildOptions{}); err != nil {
		return err
	}
	return h.Runner.Run(ctx, host.Cmd(binary, args...).In(backendDir).WithEnv("DATA_DIR="+dataDir))
}
