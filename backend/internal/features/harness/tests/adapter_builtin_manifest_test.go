package tests

import (
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// adapterBuiltinManifests writes each harness Remote ships today as a Manifest,
// with the values in its integration/<name>/factory.go and profile.go. It
// proves the contract can express all of them; none of them uses it yet.
func adapterBuiltinManifests() map[string]adapter.Manifest {
	return map[string]adapter.Manifest{
		"claude": {
			ID: service.ProviderClaude, Label: "Claude",
			Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "claude", PackageName: "@anthropic-ai/claude-code",
				Version: provisioning.MustCLIVersion("CLAUDE_CODE_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: adapter.Features{
				Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    adapter.TurnFeatures{PlanMode: true, BackgroundJobs: true},
				Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
				Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true},
			},
			Auth: adapter.Auth{Methods: []adapter.SignInMethod{
				{
					ID: "subscription", Label: "Claude subscription", Kind: adapter.AuthPastedCode,
					Instructions: "Starts `claude auth login --claudeai` on the host. Sign in with your Anthropic subscription; credentials are shared with project containers.",
					Login: adapter.LoginCommand{
						Args:       []string{"auth", "login", "--claudeai"},
						Env:        []string{"CLAUDE_CODE_FULL_SIGN_IN_LINK=1"},
						URLPattern: `https://(?:claude\.ai|claude\.com/cai)/oauth/authorize\?[^[:space:][:cntrl:]]+`,
						// The CLI must print its link within 15 seconds.
						ReadyTimeout: 15 * time.Second,
						Timeout:      10 * time.Minute,
					},
					// The platform always sets CLAUDE_CONFIG_DIR, which keeps
					// .claude.json inside the home too.
					Credentials: adapter.Credentials{
						Files:     []string{".credentials.json", ".claude.json"},
						Refreshed: true,
						StripEnv:  []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_SECURESTORAGE_CONFIG_DIR"},
					},
					SavedAccounts: true,
				},
				// Remote offers neither of these today; they show how Claude's
				// other documented sign-ins are declared. Bedrock uses
				// CLAUDE_CODE_USE_BEDROCK and the standard AWS variables.
				{
					ID: "api-key", Label: "Anthropic API key", Kind: adapter.AuthAPIKey,
					Instructions:  "Paste an API key from the Claude Console.",
					Key:           adapter.KeyForm{Fields: []adapter.KeyField{{Label: "API key", EnvVar: "ANTHROPIC_API_KEY", Secret: true}}},
					SavedAccounts: true,
				},
				{
					ID: "bedrock", Label: "Amazon Bedrock", Kind: adapter.AuthAPIKey,
					Instructions: "Enter the AWS region and an access key allowed to use Bedrock.",
					Key: adapter.KeyForm{
						Fields: []adapter.KeyField{
							{Label: "AWS region", EnvVar: "AWS_REGION"},
							{Label: "Access key ID", EnvVar: "AWS_ACCESS_KEY_ID", Secret: true},
							{Label: "Secret access key", EnvVar: "AWS_SECRET_ACCESS_KEY", Secret: true},
						},
						Env: []string{"CLAUDE_CODE_USE_BEDROCK=1"},
					},
				},
			}},
			// Images and PDFs go in as content blocks over stream-json, and
			// Remote's own context export already sends /compact.
			Input: adapter.InputSupport{
				Parts:      []adapter.PartKind{adapter.PartImage, adapter.PartFile, adapter.PartSkill, adapter.PartCommand},
				MediaTypes: []string{"image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf"},
				Commands:   []string{"compact"},
			},
			Home: adapter.Home{
				Dir: ".claude", EnvVar: "CLAUDE_CONFIG_DIR",
				Shared: []string{"CLAUDE.md", "settings.json", "settings.local.json", "commands", "skills", "plugins"},
			},
			Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, WorkspaceDir: ".claude", LegacyRoots: []string{"/root/.claude/skills"}},
			// --mcp-config takes stdio and HTTP servers.
			MCP: adapter.MCPSupport{Transports: []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPHTTP}},
			// `claude plugin` and `claude mcp` manage what is installed in
			// its home.
			Extensions: adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin, adapter.ExtensionMCPServer}},
			// Remote exposes none of these today; they show how Claude's own
			// flags would be declared: --system-prompt,
			// --append-system-prompt, --max-turns, --max-budget-usd,
			// --allowedTools, --disallowedTools, and --strict-mcp-config.
			Options: adapter.OptionSet{
				{ID: adapter.StandardSystemPrompt, Label: "System prompt", Type: adapter.OptionText},
				{ID: adapter.StandardAppendSystemPrompt, Label: "Extra instructions", Type: adapter.OptionText},
				{ID: adapter.StandardMaxTurns, Label: "Max turns", Type: adapter.OptionNumber, Min: adapterPtr(1.0)},
				{ID: adapter.StandardMaxBudgetUSD, Label: "Max budget (USD)", Type: adapter.OptionNumber, Min: adapterPtr(0.0)},
				{ID: adapter.StandardAllowedTools, Label: "Allowed tools", Type: adapter.OptionList},
				{ID: adapter.StandardDeniedTools, Label: "Denied tools", Type: adapter.OptionList},
				{ID: "claude.strict_mcp_config", Label: "Only Remote's MCP servers", Type: adapter.OptionBool},
			},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "claude-home", HostDirectory: "claude", ContainerPath: "/root/.claude"},
			},
		},
		"codex": {
			ID: service.ProviderCodex, Label: "Codex",
			Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
			Default:           true,
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "codex", PackageName: "@openai/codex",
				Version: provisioning.MustCLIVersion("CODEX_CLI_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: adapter.Features{
				Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    adapter.TurnFeatures{PlanMode: true, ExecutionPolicies: true, Steering: true, BackgroundJobs: true, Interactions: true},
				Handoff:  adapter.HandoffFeatures{NativeCompaction: true, NativeHistoryImport: true, ProbeIncoming: true},
				Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true},
			},
			Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
				ID: "chatgpt", Label: "ChatGPT", Kind: adapter.AuthDeviceCode,
				Instructions: "Starts `codex login --device-auth` on the host. Sign in with ChatGPT so Codex uses subscription limits instead of API-key billing.",
				Login: adapter.LoginCommand{
					Args:         []string{"login", "--device-auth"},
					URLPattern:   `https://auth\.openai\.com/codex/device`,
					CodePattern:  `[A-Z0-9]{4}-[A-Z0-9]{5}`,
					ReadyTimeout: 8 * time.Second, Timeout: 16 * time.Minute, CodeTTL: 15 * time.Minute,
				},
				Credentials:   adapter.Credentials{Files: []string{"auth.json"}, Refreshed: true, StripEnv: []string{"OPENAI_API_KEY"}},
				SavedAccounts: true,
			}}},
			// turn/start takes localImage (a path), skill, and mention items,
			// and thread/compact/start compacts on demand.
			Input: adapter.InputSupport{
				Parts:       []adapter.PartKind{adapter.PartImage, adapter.PartSkill, adapter.PartMention, adapter.PartCommand},
				FilesOnDisk: true,
				Commands:    []string{"compact"},
			},
			Home:   adapter.Home{Dir: ".codex", EnvVar: "CODEX_HOME", Shared: []string{"AGENTS.md", "config.toml", "skills"}},
			Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, WorkspaceDir: ".codex", HomeDir: "skills", LegacyRoots: []string{"/root/.codex/skills"}},
			// Servers go in as -c mcp_servers.<name>... overrides. Only
			// stdio is declared until HTTP is checked on the pinned CLI.
			MCP: adapter.MCPSupport{Transports: []adapter.MCPTransport{adapter.MCPStdio}},
			// Examples of Codex config keys as options: web_search and
			// features.multi_agent, passed with -c.
			Options: adapter.OptionSet{
				{ID: adapter.StandardWebSearch, Label: "Web search", Type: adapter.OptionBool},
				{ID: "codex.multi_agent", Label: "Subagents", Type: adapter.OptionBool},
			},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "codex-home", HostDirectory: "codex", ContainerPath: "/root/.codex"},
			},
		},
		"minimax": {
			ID: service.ProviderMiniMax, Label: "MiniMax",
			Scopes: []adapter.Scope{adapter.ScopeProject},
			Install: provisioning.CLISpec{
				Binary: "codex", PackageName: "@openai/codex",
				Version: provisioning.MustCLIVersion("CODEX_CLI_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: adapter.Features{
				Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    adapter.TurnFeatures{PlanMode: true, ExecutionPolicies: true, Steering: true, BackgroundJobs: true, Interactions: true},
				Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
				Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks, Quota: true},
			},
			Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
				ID: "token-plan", Label: "MiniMax Token Plan", Kind: adapter.AuthAPIKey,
				Instructions: "MiniMax is available only with a Token Plan subscription. Add a Token Plan subscription key to use it in project chats; pay-as-you-go API keys are not supported.",
				Key: adapter.KeyForm{
					CreateURL:   "https://platform.minimax.io/subscribe/token-plan",
					CreateLabel: "Get a MiniMax Token Plan subscription key",
					Fields:      []adapter.KeyField{{Label: "MiniMax Token Plan subscription key", EnvVar: "MINIMAX_API_KEY", Secret: true}},
				},
				Credentials:   adapter.Credentials{StripEnv: []string{"OPENAI_API_KEY"}},
				SavedAccounts: true,
			}}},
			// The Codex app-server, with models that read images.
			Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartImage, adapter.PartSkill, adapter.PartMention}, FilesOnDisk: true},
			// MiniMax runs the Codex CLI with its own CODEX_HOME.
			Home:   adapter.Home{Dir: ".minimax", EnvVar: "CODEX_HOME"},
			Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, WorkspaceDir: ".minimax", HomeDir: "skills"},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "minimax-home", HostDirectory: "minimax", ContainerPath: "/root/.minimax"},
			},
		},
		"kimi": {
			ID: service.ProviderKimi, Label: "Kimi",
			Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "kimi", PackageName: "@moonshot-ai/kimi-code",
				Version: provisioning.MustCLIVersion("KIMI_CODE_VERSION"), InstallMode: provisioning.InstallWithImageRepair,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 8 * time.Minute, WaitTimeout: 5 * time.Minute,
			},
			Features: adapter.Features{
				Sessions: adapter.SessionFeatures{Resume: true, BindsInstructions: true},
				Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
				Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
			},
			Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
				ID: "subscription", Label: "Kimi Code subscription", Kind: adapter.AuthDeviceCode,
				Instructions: "Starts `kimi login` on the host. Sign in with your Kimi Code subscription using the displayed device code.",
				Login: adapter.LoginCommand{
					Args:         []string{"login"},
					URLPattern:   `https://www\.kimi\.com/code/authorize_device\S*`,
					CodePattern:  `[A-Z0-9]{4}-[A-Z0-9]{4,6}`,
					ReadyTimeout: 8 * time.Second, Timeout: 30 * time.Minute, CodeTTL: 29 * time.Minute,
				},
				Credentials: adapter.Credentials{Directory: "credentials", Refreshed: true},
			}}},
			// Print mode takes text only; `kimi acp` advertises image
			// prompts, so images would need an ACP protocol.
			Input:  adapter.InputSupport{},
			Home:   adapter.Home{Dir: ".kimi-code", EnvVar: "KIMI_CODE_HOME"},
			Skills: adapter.Skills{Invocation: adapter.SkillsInstructions},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "kimi-home", HostDirectory: "kimi", ContainerPath: "/root/.kimi-code"},
			},
		},
		"antigravity": {
			ID: service.ProviderAntigravity, Label: "Antigravity",
			Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
			Install: provisioning.CLISpec{
				Binary: "agy", Version: provisioning.MustCLIVersion("ANTIGRAVITY_CLI_VERSION"), InstallMode: provisioning.InstallWithScript,
				// The real script downloads the pinned release and checks its
				// SHA-512; any non-empty script satisfies the manifest here.
				InstallScript: "install the pinned agy release",
				VersionArgs:   []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 8 * time.Minute, WaitTimeout: 5 * time.Minute,
			},
			Features: adapter.Features{
				Sessions: adapter.SessionFeatures{Resume: true},
				Turns:    adapter.TurnFeatures{PlanMode: true},
				Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
			},
			// The Gemini API key also needs "modelProvider": "gemini" in agy's
			// settings, which the adapter writes when LaunchContext.Method
			// names it. Remote offers only the Google account today.
			Auth: adapter.Auth{Methods: []adapter.SignInMethod{
				{
					ID: "google", Label: "Google account", Kind: adapter.AuthExternal,
					Instructions: "Open the project's Terminal application, run `agy`, and complete its sign-in flow.",
				},
				{
					ID: "gemini-api-key", Label: "Gemini API key", Kind: adapter.AuthAPIKey,
					Instructions: "Paste a Gemini API key.",
					Key:          adapter.KeyForm{Fields: []adapter.KeyField{{Label: "Gemini API key", EnvVar: "GEMINI_API_KEY", Secret: true}}},
				},
			}},
			// Its stream input takes text blocks only.
			Input: adapter.InputSupport{},
			// agy keeps its config, rules, and state under ~/.gemini.
			Home:   adapter.Home{Dir: ".gemini"},
			Skills: adapter.Skills{Invocation: adapter.SkillsInstructions},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "antigravity-home", HostDirectory: "antigravity", ContainerPath: "/root/.gemini/antigravity-cli"},
			},
		},
	}
}

// adapterPtr returns a pointer to value.
func adapterPtr(value float64) *float64 {
	return &value
}

// TestAdapterBuiltinHarnessesFitTheManifest checks that every shipped harness can be
// written as a valid manifest, and that exactly one is the default.
func TestAdapterBuiltinHarnessesFitTheManifest(t *testing.T) {
	defaults := 0
	for name, manifest := range adapterBuiltinManifests() {
		if err := manifest.Validate(); err != nil {
			t.Errorf("%s: Validate() = %v", name, err)
		}
		if string(manifest.ID) != name {
			t.Errorf("%s: ID = %q", name, manifest.ID)
		}
		if manifest.Default {
			defaults++
		}
	}
	if defaults != 1 {
		t.Errorf("%d default harnesses, want 1", defaults)
	}
}
