// Package migrationcheck runs the installer's disk-space check independently
// of the checkout on disk, which the updater can replace with any release.
package migrationcheck

import (
	"context"
	_ "embed"
	"fmt"
	"os/exec"
	"strings"
)

//go:embed check.py
var script string

func Check(ctx context.Context, dataDir string) error {
	cmd := exec.CommandContext(ctx, "python3", "-", dataDir)
	cmd.Stdin = strings.NewReader(script)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("conversation migration space check: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
