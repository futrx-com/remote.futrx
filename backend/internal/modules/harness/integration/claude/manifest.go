package claude

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes Claude Code to the platform: it runs on the host and in
// project containers; resumes and forks sessions, also at a completed turn;
// runs plan mode natively; reads or compacts its own session for a handoff;
// reports plan limits; and signs in with a Claude subscription through
// Remote, which runs `claude auth login --claudeai` and passes it the
// pasted code. Users may keep several saved accounts, each run in its own
// copy of the CLI home with the user's settings, commands, skills, and
// plugins linked in. The login, .credentials.json in the home and
// .claude.json beside it, is refreshed by runs: it is copied into project
// containers, also when they start, and back after each run. Variables that
// would replace the subscription login, such as ANTHROPIC_API_KEY, are
// removed from everything that uses it. It reads skills from the
// workspace's .claude/skills, which the platform links to the project's
// skills, and from its home, where account skills synced from claude.ai
// follow the login into every container; a selected skill is a slash
// command (https://code.claude.com/docs/en/skills). Its own
// compaction can be turned off and its threshold set; it follows the
// default compaction rules.
//
// Not claimed, and why:
//   - Limit resets: Anthropic offers them on claude.ai and in its apps, not
//     in Claude Code, so LimitResetGuide links there
//     (https://support.claude.com/en/articles/17007452-what-is-a-limit-reset).
//   - Steering: print mode takes one prompt. Interactions support the
//     app-owned SDK MCP channel for replacement tools.
//   - Native history import and probing incoming history: handoffs into
//     Claude quote the history in the prompt.
//   - Input beyond text and skills, external MCP servers and extensions.
//   - An API key or a cloud provider: Remote offers only the subscription.
func manifest() adapter.Manifest {
	return adapter.Manifest{
		Options:           nativeOptions(),
		ID:                service.ProviderClaude,
		Label:             "Claude",
		Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		UnlocksOnboarding: true,
		Install:           CLISpec(),
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{Interactions: true, BackgroundJobs: true, PlanMode: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{AppOverrides: true, CustomTools: true, ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        signInLabel,
			Kind:         adapter.AuthPastedCode,
			Instructions: signInInstructions,
			Login: adapter.LoginCommand{
				Args:         []string{"auth", "login", "--claudeai"},
				Env:          []string{fullSignInLinkEnv},
				URLPattern:   loginURLPattern,
				ReadyTimeout: loginReadyTimeout,
				Timeout:      loginTimeout,
			},
			Credentials: adapter.Credentials{
				Files:      []string{credentialsFile, globalConfigFile},
				Env:        []string{DisableAutoUpdater},
				AuthPolicy: adapter.ManagedOAuth(),
				// The CLI keeps a login's tokens under
				// CLAUDE_SECURESTORAGE_CONFIG_DIR when set, outside the home.
				StripEnv: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_SCOPES", "CLAUDE_SECURESTORAGE_CONFIG_DIR"},
			},
			SavedAccounts: true,
		}}},
		LimitResetGuide: &adapter.LimitResetGuide{Note: limitResetNote, URL: limitResetURL, Label: limitResetLabel},
		Home: adapter.Home{
			ProjectScoped: true,
			Dir:           homeDir,
			EnvVar:        homeVariable,
			// Claude Code 2.1.347+ reads user instructions only from the
			// selected CLAUDE_CONFIG_DIR, including its rules directory.
			Shared: []string{"CLAUDE.md", "rules", "settings.json", "settings.local.json", "commands", "skills", "plugins"},
			Beside: []string{globalConfigFile},
		},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: homeDir + "/" + skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: syncedSkillsDir, Portable: true},
		}},
		// No Tokenizer: Anthropic publishes none for its current models,
		// only a token-counting API that needs an API key, which Remote
		// does not have for a Claude subscription.
		Compaction: adapter.Compaction{
			Auto:  compaction.AutoSupport{Disable: true, Threshold: true, MinPercent: 1, MaxPercent: 100},
			Rules: compaction.DefaultRules(),
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "claude-home",
			HostDirectory: "claude",
			ContainerPath: containerHome,
		}},
	}
}

// BackgroundWaitOption scopes Claude Code's print-mode wait to the harness
// using it. Vendor pairings share this behavior regardless of model catalog.
func BackgroundWaitOption(id service.ProviderID) adapter.Option {
	return adapter.Option{
		Global: true, ID: string(id) + backgroundWaitSuffix, Label: "Background task wait", Type: adapter.OptionChoice,
		Description: "How long Claude waits for background tasks after its reply. Leave unset for the CLI default. Remote can still stop the run.",
		Choices: []adapter.Choice{
			{Value: "600000", Label: "10 minutes"},
			{Value: "1800000", Label: "30 minutes"},
			{Value: "3600000", Label: "1 hour"},
			{Value: "0", Label: "No Claude wait limit"},
		},
	}
}

// nativeOptions keeps Anthropic model aliases and cost estimates out of
// vendor pairings, which have their own model names and pricing.
func nativeOptions() adapter.OptionSet {
	minimum := 0.01
	return adapter.OptionSet{
		BackgroundWaitOption(service.ProviderClaude),
		{Global: true, ID: optionFallbackModel, Label: "Fallback model", Type: adapter.OptionChoice,
			Description: "Model to try if the primary model is unavailable (--fallback-model).",
			Choices: []adapter.Choice{
				{Value: "sonnet", Label: "Sonnet"},
				{Value: "haiku", Label: "Haiku"},
				{Value: "opus", Label: "Opus"},
			},
		},
		{Global: true, ID: adapter.StandardMaxBudgetUSD, Label: "Run budget (USD)", Type: adapter.OptionNumber, Min: &minimum,
			Description: "Ask Claude Code to stop at this estimated API cost per run (--max-budget-usd). This does not enforce an account spending limit."},
	}
}
