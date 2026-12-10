package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Profile returns Codex's complete provisioning policy.
func Profile() provisioning.Profile {
	return provisioning.Profile{
		ID:  string(service.ProviderCodex),
		CLI: codexharness.NewCLISpec("Codex", "codex"),
		Credentials: provisioning.CredentialSpec{
			Name:         "codex",
			HostDir:      hostCodexDir,
			ContainerDir: containerCodexDir,
			Files: []provisioning.CredentialFile{
				{
					HostPath:          hostCodexAuth,
					ContainerPath:     containerCodexAuth,
					Mode:              "600",
					PushRequired:      true,
					PullRequired:      true,
					HostAuthoritative: true,
				},
			},
			SeedOnLaunch: true,
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "codex-home",
			HostDirectory: "codex",
			ContainerPath: containerCodexDir,
		}},
		WorkspaceSkills: &provisioning.WorkspaceSkills{
			WorkspaceHome: workspaceCodexHome,
			HomeSkillsDir: containerCodexSkills,
		},
	}
}
