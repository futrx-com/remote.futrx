package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes Codex to the platform: it runs on the host and in
// project containers through `codex app-server`; resumes and forks
// threads, also at a completed turn; runs plan mode natively; applies the
// user's approval and sandbox policies and asks the user for approvals and
// answers during a turn; reads or compacts its own threads for a handoff,
// imports incoming history into an isolated thread, and compacts it there
// to check that it fits; reports plan limits; and signs in with ChatGPT
// through Remote, which runs `codex login --device-auth` and shows its
// link and code. Users may keep several saved accounts, each run in its
// own copy of the CLI home with the user's AGENTS.md, config.toml, and
// skills linked in. The login, auth.json, is refreshed by runs: it is
// copied into project containers, also when they start, and back after
// each run. OPENAI_API_KEY, which would bill an API key instead of the
// subscription, is removed from everything that uses it, and a login that
// is an API key does not count as signed in. A selected skill is a $name
// mention (https://developers.openai.com/codex/skills).
//
// Not claimed, and why:
//   - Steering: Remote sends one turn per run.
//   - Input beyond text and skills, MCP servers, and extensions:
//     Remote sends Codex text and skills alone, and its preferences
//     (effort, service tier, approval and sandbox policies) arrive with the
//     request.
//   - An API key: Remote offers only the subscription.
func manifest() adapter.Manifest {
	return adapter.Manifest{
		Options:           adapter.OptionSet{WebSearchOption()},
		ID:                service.ProviderCodex,
		Label:             label,
		Default:           true,
		Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		UnlocksOnboarding: true,
		Install:           NewCLISpec(label, string(service.ProviderCodex)),
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{BackgroundJobs: true, PlanMode: true, ExecutionPolicies: true, Interactions: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true, NativeHistoryImport: true, ProbeIncoming: true},
			Platform: adapter.PlatformFeatures{AppOverrides: true, CustomTools: true, ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true, LimitResets: true},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        signInLabel,
			Kind:         adapter.AuthDeviceCode,
			Instructions: signInInstructions,
			Login: adapter.LoginCommand{
				Args:         []string{"login", "--device-auth"},
				URLPattern:   deviceURLPattern,
				CodePattern:  deviceCodePattern,
				ReadyTimeout: deviceLoginReadyTimeout,
				Timeout:      deviceLoginTimeout,
				CodeTTL:      deviceLoginTTL,
			},
			Credentials: adapter.Credentials{
				Files:      []string{credentialFile},
				AuthPolicy: adapter.ManagedOAuth(),
				StripEnv:   []string{apiKeyVariable},
			},
			SavedAccounts: true,
		}}},
		LimitResetGuide: &adapter.LimitResetGuide{Note: limitResetNote},
		Home: adapter.Home{
			ProjectScoped: true,
			Dir:           homeDir,
			EnvVar:        homeVariable,
			Shared:        []string{"AGENTS.md", "config.toml", "skills"},
		},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootWorkspace, Path: homeDir + "/" + skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
			{Root: adapter.SkillRootUserHome, Path: adapter.ProjectSkillsFolder},
		}},
		// Codex's models count tokens with o200k_base.
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules(), Tokenizer: compaction.TokenizerO200kBase},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "codex-home",
			HostDirectory: "codex",
			ContainerPath: containerCodexDir,
		}},
	}
}

// WebSearchOption controls the app server's built-in search tool.
func WebSearchOption() adapter.Option {
	return adapter.Option{Global: true, ID: adapter.StandardWebSearch, Label: "Cached web search", Type: adapter.OptionBool,
		Description: "Enable cached web search or disable built-in search. Leave unset to inherit Codex configuration. Availability depends on the model provider."}
}
