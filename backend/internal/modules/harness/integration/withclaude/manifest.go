package withclaude

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes Claude Code with vendor's models to the platform: the
// Claude Code CLI, installed as for Claude, pointed at the vendor's
// Anthropic-compatible endpoint, in project chats only. It resumes and
// forks sessions, also at a completed turn; runs plan mode; compacts its
// own session for a handoff; and reports plan limits when the vendor has
// some Remote reads. It signs in with the vendor's API key, or several
// named ones, which reach each run in ANTHROPIC_AUTH_TOKEN; variables that
// would send another login, or send the key elsewhere, are removed. Its
// home, .withclaude/<vendor>, apart from Claude's and every other vendor's,
// keeps its sessions across container replacement in the folder all these
// harnesses share. It reads skills from the workspace's
// .claude/skills and its home; a selected skill is a slash command.
//
// Not claimed, and why:
//   - Host chats: the host's Claude Code belongs to the Claude harness.
//   - Steering and interactions: print mode takes one
//     prompt, and Remote approves every tool.
//   - Importing or probing incoming history: handoffs into Claude Code
//     quote the history in the prompt.
//   - Efforts and Fast mode: they are Claude models' settings.
func manifest(vendor vendor) adapter.Manifest {
	install := claude.CLISpec()
	install.Name = vendor.harnessLabel()
	return adapter.Manifest{
		Options: adapter.OptionSet{claude.BackgroundWaitOption(vendor.providerID())},
		ID:      vendor.providerID(),
		Label:   vendor.harnessLabel(),
		Scopes:  []adapter.Scope{adapter.ScopeProject},
		Install: install,
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{Interactions: true, BackgroundJobs: true, PlanMode: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{AppOverrides: true, CustomTools: true, ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: vendor.Quota != nil},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        vendor.KeyLabel,
			Kind:         adapter.AuthAPIKey,
			Instructions: "Claude Code sends this chat to " + vendor.Label + " with your " + vendor.KeyLabel + ".",
			Key: adapter.KeyForm{
				CreateURL:   vendor.KeyURL,
				CreateLabel: vendor.KeyURLLabel,
				Fields:      []adapter.KeyField{{Label: vendor.KeyLabel, EnvVar: tokenVariable, Secret: true}},
				Env:         vendor.keyEnvironment(),
			},
			Credentials: adapter.Credentials{Env: []string{claude.DisableAutoUpdater}, StripEnv: []string{
				// Another login would be used in the key's place, or sent to
				// the vendor with it.
				"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_SECURESTORAGE_CONFIG_DIR", "ANTHROPIC_CUSTOM_HEADERS",
				// These would send the key to a cloud provider instead.
				"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY",
			}},
			SavedAccounts: true,
		}}},
		Home:  adapter.Home{Dir: vendor.homeDir(), EnvVar: homeVariable},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: workspaceSkillsDir},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
		}},
		Compaction: adapter.Compaction{
			Auto:  compaction.AutoSupport{Disable: true, Threshold: true, MinPercent: 1, MaxPercent: 100},
			Rules: compaction.DefaultRules(),
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        stateDevice,
			HostDirectory: stateHostDirectory,
			ContainerPath: containerUserHome + "/" + stateDir,
		}},
		Pairing:         &adapter.Pairing{Family: family, FamilyLabel: familyLabel, Vendor: vendor.Label},
		LimitResetGuide: vendor.LimitResetGuide,
	}
}
