package minimax

import (
	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
)

var miniMaxProfile = provisioning.Profile{
	ID: string(harness.ProviderMiniMax),
	CLI: codexharness.NewCLISpec(
		configconstants.MiniMaxCLIName,
		configconstants.MiniMaxImageLabel,
	),
	Credentials: provisioning.CredentialSpec{Name: configconstants.MiniMaxCredentialName},
	PersistentState: []provisioning.PersistentDirectory{{
		Device:        configconstants.MiniMaxPersistentDevice,
		HostDirectory: configconstants.MiniMaxHostDirectory,
		ContainerPath: configconstants.MiniMaxContainerHome,
	}},
	WorkspaceSkills: &provisioning.WorkspaceSkills{
		WorkspaceHome: configconstants.MiniMaxWorkspaceHome,
		HomeSkillsDir: configconstants.MiniMaxContainerSkills,
	},
}

// Profile returns MiniMax's isolated Codex runtime policy.
func Profile() provisioning.Profile {
	return miniMaxProfile.Clone()
}
