// Package infra exposes installer checks to the running backend, even after a checkout change.
package infra

import (
	"context"
	_ "embed"
	"fmt"
	"os/exec"
	"strings"
)

//go:embed install.sh
var installer string

func CheckChatSpace(ctx context.Context, dataDir string) error {
	cmd := exec.CommandContext(ctx, "bash", "-s", "--", "--check-chat-space", dataDir)
	cmd.Stdin = strings.NewReader(installer)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("conversation migration space check: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
