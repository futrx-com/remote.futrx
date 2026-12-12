package minimax

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// manifest describes MiniMax to the platform: the Codex CLI's app server
// pointed at MiniMax's Responses endpoint, in project chats only, paired
// as "MiniMax (Codex)" with the other harnesses that run Codex against
// another vendor's models. Its ID stays "minimax", which chats and saved
// keys hold. It
// resumes and forks threads, also at a completed turn; runs plan mode;
// applies the user's approval and sandbox policies and asks the user for
// approvals and answers during a turn; compacts its own threads for a
// handoff; and reports plan limits. It signs in with a MiniMax Token Plan
// subscription key, or several named ones, which reach each run in
// MINIMAX_API_KEY; OPENAI_API_KEY is removed. Its home, apart from Codex's,
// is .minimax, where each run's model catalog lives. A selected skill is a
// $name mention, as for Codex.
//
// Not claimed, and why:
//   - Host chats: MiniMax runs in project containers.
//   - Steering and background jobs: Remote sends one turn per run.
//   - Importing or probing incoming history: handoffs into MiniMax quote
//     the history in the prompt.
//   - A token counter: MiniMax publishes none Remote ships; handoffs are
//     estimated.
func manifest() adapter.Manifest {
	return adapter.Manifest{
		ID:      service.ProviderMiniMax,
		Label:   MiniMaxHarnessLabel,
		Scopes:  []adapter.Scope{adapter.ScopeProject},
		Install: codexharness.NewCLISpec(MiniMaxCLIName, MiniMaxImageLabel),
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{PlanMode: true, ExecutionPolicies: true, Interactions: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        signInLabel,
			Kind:         adapter.AuthAPIKey,
			Instructions: MiniMaxAuthInstructions,
			Key: adapter.KeyForm{
				CreateURL:   MiniMaxAPIKeyCreateURL,
				CreateLabel: MiniMaxAPIKeyCreateLabel,
				Fields:      []adapter.KeyField{{Label: MiniMaxAPIKeyCredentialLabel, EnvVar: MiniMaxAPIKeyEnvironment, Secret: true}},
			},
			Credentials:   adapter.Credentials{StripEnv: []string{openAIKeyVariable}},
			SavedAccounts: true,
		}}},
		Home:  adapter.Home{Dir: homeDir, EnvVar: homeVariable},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootWorkspace, Path: homeDir + "/" + skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
		}},
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules()},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        MiniMaxPersistentDevice,
			HostDirectory: MiniMaxHostDirectory,
			ContainerPath: MiniMaxContainerHome,
		}},
		Pairing: &adapter.Pairing{Family: pairingFamily, FamilyLabel: pairingFamilyLabel, Vendor: MiniMaxLabel},
	}
}
