package runtime

import (
	"context"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"os/exec"
	"regexp"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

var sessionFileID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// VerifyAccountSession checks the selected account's private home in the
// environment where the CLI will run. No other account directory is searched.
func VerifyAccountSession(ctx context.Context, provider service.ProviderID, id, container, hostHome, containerHome string) error {
	if !sessionFileID.MatchString(id) {
		return harness.ErrUnverifiedSession
	}
	home := hostHome
	if container != "" {
		home = containerHome
	}
	var dirs []string
	var name string
	switch provider {
	case service.ProviderCodex:
		dirs, name = []string{home + "/sessions", home + "/archived_sessions"}, "rollout-*-"+id+".jsonl"
	case service.ProviderClaude:
		dirs, name = []string{home + "/projects"}, id+".jsonl"
	default:
		return harness.ErrUnverifiedSession
	}
	const check = `name=$1; shift
for dir do
  [ -d "$dir" ] || continue
  match=$(find "$dir" -type f -name "$name" -print -quit) || exit 2
  [ -z "$match" ] || exit 0
done
exit 1`
	args := append([]string{"-c", check, "verify-session", name}, dirs...)
	cmd := exec.CommandContext(ctx, "sh", args...)
	if container != "" {
		cmd = BuildContainerCommand(ctx, ContainerCommandSpec{ContainerName: container, WorkingDirectory: "/", Binary: "sh", Arguments: args})
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return harness.ErrUnverifiedSession
		}
		return fmt.Errorf("check saved conversation: %w", err)
	}
	return nil
}
