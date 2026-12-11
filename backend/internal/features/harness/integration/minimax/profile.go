package minimax

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Profile returns MiniMax's isolated Codex runtime policy.
func Profile() provisioning.Profile {
	return provisioning.Profile{
		ID: string(service.ProviderMiniMax),
		CLI: codexharness.NewCLISpec(
			MiniMaxCLIName,
			MiniMaxImageLabel,
		),
		Credentials: provisioning.CredentialSpec{Name: MiniMaxCredentialName},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        MiniMaxPersistentDevice,
			HostDirectory: MiniMaxHostDirectory,
			ContainerPath: MiniMaxContainerHome,
		}},
		WorkspaceSkills: &provisioning.WorkspaceSkills{
			WorkspaceHome: MiniMaxWorkspaceHome,
			HomeSkillsDir: MiniMaxContainerSkills,
		},
	}
}
