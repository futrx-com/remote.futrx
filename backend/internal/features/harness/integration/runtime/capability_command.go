package runtime

import (
	"context"
	"os/exec"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// NewCapabilityCommand constructs a provider probe for the host or selected
// project container. Host probes inherit the server's environment from host,
// with adapter overrides. Project probes use lxc exec from /workspace and pass only the
// adapter's explicit environment overrides to that invocation.
func NewCapabilityCommand(
	ctx context.Context,
	req service.CapabilityRequest,
	host service.HostEnvironment,
	environment []string,
	binary string,
	args ...string,
) *exec.Cmd {
	if strings.TrimSpace(req.ContainerName) == "" {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Env = mergeEnvironment(host.Variables(), environment)
		return cmd
	}
	lxcArgs := []string{"exec", "--cwd", service.ProjectWorkspacePath}
	for _, entry := range environment {
		lxcArgs = append(lxcArgs, "--env", entry)
	}
	lxcArgs = append(lxcArgs, req.ContainerName, "--", binary)
	lxcArgs = append(lxcArgs, args...)
	return exec.CommandContext(ctx, "lxc", lxcArgs...)
}

// mergeEnvironment returns base without the variables that overrides sets,
// followed by overrides, so an override always wins. Base entries without
// "=" are kept.
func mergeEnvironment(base, overrides []string) []string {
	overridden := make(map[string]struct{}, len(overrides))
	for _, entry := range overrides {
		name, _, found := strings.Cut(entry, "=")
		if found {
			overridden[name] = struct{}{}
		}
	}

	merged := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		name, _, found := strings.Cut(entry, "=")
		if found {
			if _, replaced := overridden[name]; replaced {
				continue
			}
		}
		merged = append(merged, entry)
	}
	return append(merged, overrides...)
}
