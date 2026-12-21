package kimi

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes Kimi Code to the platform: it runs on the host and in
// project containers; resumes sessions, fixing the project instructions
// when one is created; exports or compacts its own session for a handoff;
// signs in with a Kimi Code subscription through Remote, which runs
// `kimi login` and shows its device code, and whose login, a folder of
// files Kimi refreshes, is copied into projects and back after each run;
// lets users keep several saved accounts, each run in its own Kimi home
// with the user's skills linked in and the host's config.toml copied in;
// reads skills from the workspace's .kimi-code/skills and .agents/skills
// and from its home and the user's .agents/skills, invoking a selected one
// as /skill:<name> (https://moonshotai.github.io/kimi-code/en/customization/skills.md);
// and follows the default compaction
// rules.
//
// Not claimed, and why:
//   - Fork: Kimi forks only a session's current end, so a chat forked at an
//     earlier turn starts a fresh session.
//   - Plan mode: Kimi refuses --plan with --prompt; its plan mode needs the
//     interactive terminal.
//   - Input beyond text and skills and MCP servers: print mode
//     takes one text prompt and no MCP configuration.
//   - Quota: Kimi reports no plan limits headlessly.
//   - Control over its own compaction: Kimi cannot turn it off, and reads
//     its threshold (loop_control.compaction_trigger_ratio) only from
//     config.toml, with no flag or variable a run could set.
func manifest() adapter.Manifest {
	return adapter.Manifest{
		Options: adapter.OptionSet{{
			Global: true, ID: optionDefaultModel, Label: "Default model alias", Type: adapter.OptionString, SessionBound: true,
			Description: "Use a configured Kimi model alias when starting a chat without an explicit model. Leave blank to use the account default.",
			Pattern:     `^[a-zA-Z0-9][a-zA-Z0-9._:\x2f@+\x2d]{0,255}$`,
		}},
		ID:                service.ProviderKimi,
		Label:             "Kimi",
		Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		UnlocksOnboarding: true,
		Install:           cliSpec(),
		Features: adapter.Features{
			Turns:    adapter.TurnFeatures{BackgroundJobs: true},
			Sessions: adapter.SessionFeatures{Resume: true, BindsInstructions: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        "Kimi Code subscription",
			Kind:         adapter.AuthDeviceCode,
			Instructions: signInInstructions,
			Login: adapter.LoginCommand{
				Args:         []string{"login"},
				URLPattern:   loginURLPattern,
				CodePattern:  loginCodePattern,
				ReadyTimeout: loginReadyTimeout,
				Timeout:      loginTimeout,
				CodeTTL:      loginCodeTTL,
			},
			Credentials: adapter.Credentials{
				Directory: credentialsDir, AuthPolicy: adapter.ManagedOAuth(),
				Env:      []string{globalOAuthHost, globalBaseURL, "KIMI_CODE_NO_AUTO_UPDATE=1"},
				Settings: []string{configFile},
			},
			SavedAccounts: true,
		}}},
		Home:  adapter.Home{ProjectScoped: true, Dir: homeDir, EnvVar: homeVariable, Shared: []string{skillsDir}},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: ".kimi-code/" + skillsDir},
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
			{Root: adapter.SkillRootUserHome, Path: adapter.ProjectSkillsFolder},
		}},
		// Every model Kimi Code offers (K3, K3-256k, K3.1 Pro) shares
		// Moonshot's published tokenizer.
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules(), Tokenizer: compaction.TokenizerKimi},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "kimi-home",
			HostDirectory: "kimi",
			ContainerPath: containerHome,
		}},
	}
}
