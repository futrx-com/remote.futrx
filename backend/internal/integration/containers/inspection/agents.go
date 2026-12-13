package inspection

import (
	"context"
	"strings"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	serviceprofiles "github.com/futrx-com/remote.futrx.com/internal/service/container/profiles"
)

// containerAgentInspector reports provider CLI readiness. Shared instructions
// are passed at launch, so there is no instruction file to probe.
type containerAgentInspector struct {
	commands *quickCommandRunner
	profiles serviceprofiles.Source
}

// inspect reports each CLI binary once, under the first profile that
// installs it: harnesses that share a CLI, such as Claude Code with another
// vendor's models, share its install.
func (i *containerAgentInspector) inspect(ctx context.Context, containerName string) []projectservice.AgentContainerStatus {
	profiles := i.profiles.Snapshot()
	statuses := make([]projectservice.AgentContainerStatus, 0, len(profiles))
	seen := make(map[string]bool, len(profiles))
	for _, profile := range profiles {
		if seen[profile.CLI.Binary] {
			continue
		}
		seen[profile.CLI.Binary] = true
		status := projectservice.AgentContainerStatus{ID: profile.ID, Label: profile.CLI.Name}
		if _, err := i.commands.run(ctx, "exec", containerName, "--", "which", profile.CLI.Binary); err == nil {
			status.Installed = true
			versionArgs := []string{"exec", containerName, "--", profile.CLI.Binary}
			versionArgs = append(versionArgs, profile.CLI.VersionArgs...)
			if len(profile.CLI.VersionArgs) > 0 {
				version, err := i.commands.run(ctx, versionArgs...)
				if err == nil {
					status.Version = strings.TrimSpace(version)
				}
			}
		}
		statuses = append(statuses, status)
	}
	return statuses
}
