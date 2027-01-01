package withcodex

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes Codex with vendor's models to the platform: the Codex
// CLI's app server, installed as for Codex, pointed at the vendor's
// Responses endpoint, in project chats only. It resumes and forks threads,
// also at a completed turn; runs plan mode; applies the user's approval
// and sandbox policies and asks the user for approvals and answers during
// a turn; compacts its own threads for a handoff; and reports plan limits
// when the vendor has some Remote reads. It signs in with the
// vendor's API key, or several named ones, which reach each run in the
// vendor's variable; OPENAI_API_KEY is removed. Its home,
// .withcodex/<vendor>, apart from Codex's and every other vendor's, keeps
// its threads across container replacement in the folder all these
// harnesses share, and holds each run's model catalog. A selected skill is a
// $name mention, as for Codex.
//
// Not claimed, and why:
//   - Host chats: the host's Codex belongs to the Codex harness.
//   - Steering: Remote sends one turn per run.
//   - Importing or probing incoming history: handoffs into these harnesses
//     quote the history in the prompt.
//   - Efforts: Remote leaves reasoning to the vendor.
func manifest(vendor vendor) adapter.Manifest {
	return adapter.Manifest{
		Options: adapter.OptionSet{codex.WebSearchOption()},
		ID:      vendor.providerID(),
		Label:   vendor.harnessLabel(),
		Scopes:  []adapter.Scope{adapter.ScopeProject},
		Install: codex.NewCLISpec(vendor.harnessLabel(), imageLabel),
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{BackgroundJobs: true, PlanMode: true, ExecutionPolicies: true, Interactions: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{AppOverrides: true, CustomTools: true, ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: vendor.Quota != nil},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        vendor.KeyLabel,
			Kind:         adapter.AuthAPIKey,
			Instructions: "Codex sends this chat to " + vendor.Label + " with your " + vendor.KeyLabel + ".",
			Key: adapter.KeyForm{
				CreateURL:   vendor.KeyURL,
				CreateLabel: vendor.KeyURLLabel,
				Fields:      []adapter.KeyField{{Label: vendor.KeyLabel, EnvVar: vendor.KeyVariable, Secret: true}},
			},
			Credentials:   adapter.Credentials{StripEnv: []string{openAIKeyVariable}},
			SavedAccounts: true,
		}}},
		Home:  adapter.Home{Dir: vendor.homeDir(), EnvVar: homeVariable},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
		}},
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules()},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        stateDevice,
			HostDirectory: stateHostDirectory,
			ContainerPath: containerUserHome + "/" + stateDir,
		}},
		Pairing:         &adapter.Pairing{Family: family, FamilyLabel: familyLabel, Vendor: vendor.Label},
		LimitResetGuide: vendor.LimitResetGuide,
	}
}
