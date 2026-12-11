package adapter

import (
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// builtinManifests writes each harness Remote ships today as a Manifest,
// with the values in its integration/<name>/factory.go and profile.go. It
// proves the contract can express all of them; none of them uses it yet.
func builtinManifests() map[string]Manifest {
	return map[string]Manifest{
		"claude": {
			ID: service.ProviderClaude, Label: "Claude",
			Scopes:            []Scope{ScopeHost, ScopeProject},
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "claude", PackageName: "@anthropic-ai/claude-code",
				Version: provisioning.MustCLIVersion("CLAUDE_CODE_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: Features{
				Sessions: SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    TurnFeatures{PlanMode: true, BackgroundJobs: true},
				Handoff:  HandoffFeatures{NativeCompaction: true},
				Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks, Quota: true},
			},
			Auth: Auth{Methods: []SignInMethod{
				{
					ID: "subscription", Label: "Claude subscription", Kind: AuthPastedCode,
					Instructions: "Starts `claude auth login --claudeai` on the host. Sign in with your Anthropic subscription; credentials are shared with project containers.",
					Login: LoginCommand{
						Args:       []string{"auth", "login", "--claudeai"},
						Env:        []string{"CLAUDE_CODE_FULL_SIGN_IN_LINK=1"},
						URLPattern: `https://(?:claude\.ai|claude\.com/cai)/oauth/authorize\?[^[:space:][:cntrl:]]+`,
						// The CLI must print its link within 15 seconds.
						ReadyTimeout: 15 * time.Second,
						Timeout:      10 * time.Minute,
					},
					// The platform always sets CLAUDE_CONFIG_DIR, which keeps
					// .claude.json inside the home too.
					Credentials: Credentials{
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
					ID: "api-key", Label: "Anthropic API key", Kind: AuthAPIKey,
					Instructions:  "Paste an API key from the Claude Console.",
					Key:           KeyForm{Fields: []KeyField{{Label: "API key", EnvVar: "ANTHROPIC_API_KEY", Secret: true}}},
					SavedAccounts: true,
				},
				{
					ID: "bedrock", Label: "Amazon Bedrock", Kind: AuthAPIKey,
					Instructions: "Enter the AWS region and an access key allowed to use Bedrock.",
					Key: KeyForm{
						Fields: []KeyField{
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
			Input: InputSupport{
				Parts:      []PartKind{PartImage, PartFile, PartSkill, PartCommand},
				MediaTypes: []string{"image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf"},
				Commands:   []string{"compact"},
			},
			Home: Home{
				Dir: ".claude", EnvVar: "CLAUDE_CONFIG_DIR",
				Shared: []string{"CLAUDE.md", "settings.json", "settings.local.json", "commands", "skills", "plugins"},
			},
			Skills: Skills{Invocation: SkillsSlashCommand, WorkspaceDir: ".claude", LegacyRoots: []string{"/root/.claude/skills"}},
			// --mcp-config takes stdio and HTTP servers.
			MCP: MCPSupport{Transports: []MCPTransport{MCPStdio, MCPHTTP}},
			// `claude plugin` and `claude mcp` manage what is installed in
			// its home.
			Extensions: ExtensionSupport{Kinds: []ExtensionKind{ExtensionPlugin, ExtensionMCPServer}},
			// Remote exposes none of these today; they show how Claude's own
			// flags would be declared: --system-prompt,
			// --append-system-prompt, --max-turns, --max-budget-usd,
			// --allowedTools, --disallowedTools, and --strict-mcp-config.
			Options: OptionSet{
				{ID: StandardSystemPrompt, Label: "System prompt", Type: OptionText},
				{ID: StandardAppendSystemPrompt, Label: "Extra instructions", Type: OptionText},
				{ID: StandardMaxTurns, Label: "Max turns", Type: OptionNumber, Min: ptr(1.0)},
				{ID: StandardMaxBudgetUSD, Label: "Max budget (USD)", Type: OptionNumber, Min: ptr(0.0)},
				{ID: StandardAllowedTools, Label: "Allowed tools", Type: OptionList},
				{ID: StandardDeniedTools, Label: "Denied tools", Type: OptionList},
				{ID: "claude.strict_mcp_config", Label: "Only Remote's MCP servers", Type: OptionBool},
			},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "claude-home", HostDirectory: "claude", ContainerPath: "/root/.claude"},
			},
		},
		"codex": {
			ID: service.ProviderCodex, Label: "Codex",
			Scopes:            []Scope{ScopeHost, ScopeProject},
			Default:           true,
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "codex", PackageName: "@openai/codex",
				Version: provisioning.MustCLIVersion("CODEX_CLI_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: Features{
				Sessions: SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    TurnFeatures{PlanMode: true, ExecutionPolicies: true, Steering: true, BackgroundJobs: true, Interactions: true},
				Handoff:  HandoffFeatures{NativeCompaction: true, NativeHistoryImport: true, ProbeIncoming: true},
				Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks, Quota: true},
			},
			Auth: Auth{Methods: []SignInMethod{{
				ID: "chatgpt", Label: "ChatGPT", Kind: AuthDeviceCode,
				Instructions: "Starts `codex login --device-auth` on the host. Sign in with ChatGPT so Codex uses subscription limits instead of API-key billing.",
				Login: LoginCommand{
					Args:         []string{"login", "--device-auth"},
					URLPattern:   `https://auth\.openai\.com/codex/device`,
					CodePattern:  `[A-Z0-9]{4}-[A-Z0-9]{5}`,
					ReadyTimeout: 8 * time.Second, Timeout: 16 * time.Minute, CodeTTL: 15 * time.Minute,
				},
				Credentials:   Credentials{Files: []string{"auth.json"}, Refreshed: true, StripEnv: []string{"OPENAI_API_KEY"}},
				SavedAccounts: true,
			}}},
			// turn/start takes localImage (a path), skill, and mention items,
			// and thread/compact/start compacts on demand.
			Input: InputSupport{
				Parts:       []PartKind{PartImage, PartSkill, PartMention, PartCommand},
				FilesOnDisk: true,
				Commands:    []string{"compact"},
			},
			Home:   Home{Dir: ".codex", EnvVar: "CODEX_HOME", Shared: []string{"AGENTS.md", "config.toml", "skills"}},
			Skills: Skills{Invocation: SkillsDollarMention, WorkspaceDir: ".codex", HomeDir: "skills", LegacyRoots: []string{"/root/.codex/skills"}},
			// Servers go in as -c mcp_servers.<name>... overrides. Only
			// stdio is declared until HTTP is checked on the pinned CLI.
			MCP: MCPSupport{Transports: []MCPTransport{MCPStdio}},
			// Examples of Codex config keys as options: web_search and
			// features.multi_agent, passed with -c.
			Options: OptionSet{
				{ID: StandardWebSearch, Label: "Web search", Type: OptionBool},
				{ID: "codex.multi_agent", Label: "Subagents", Type: OptionBool},
			},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "codex-home", HostDirectory: "codex", ContainerPath: "/root/.codex"},
			},
		},
		"minimax": {
			ID: service.ProviderMiniMax, Label: "MiniMax",
			Scopes: []Scope{ScopeProject},
			Install: provisioning.CLISpec{
				Binary: "codex", PackageName: "@openai/codex",
				Version: provisioning.MustCLIVersion("CODEX_CLI_VERSION"), InstallMode: provisioning.InstallWithNPM,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
			},
			Features: Features{
				Sessions: SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
				Turns:    TurnFeatures{PlanMode: true, ExecutionPolicies: true, Steering: true, BackgroundJobs: true, Interactions: true},
				Handoff:  HandoffFeatures{NativeCompaction: true},
				Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks, Quota: true},
			},
			Auth: Auth{Methods: []SignInMethod{{
				ID: "token-plan", Label: "MiniMax Token Plan", Kind: AuthAPIKey,
				Instructions: "MiniMax is available only with a Token Plan subscription. Add a Token Plan subscription key to use it in project chats; pay-as-you-go API keys are not supported.",
				Key: KeyForm{
					CreateURL:   "https://platform.minimax.io/subscribe/token-plan",
					CreateLabel: "Get a MiniMax Token Plan subscription key",
					Fields:      []KeyField{{Label: "MiniMax Token Plan subscription key", EnvVar: "MINIMAX_API_KEY", Secret: true}},
				},
				Credentials:   Credentials{StripEnv: []string{"OPENAI_API_KEY"}},
				SavedAccounts: true,
			}}},
			// The Codex app-server, with models that read images.
			Input: InputSupport{Parts: []PartKind{PartImage, PartSkill, PartMention}, FilesOnDisk: true},
			// MiniMax runs the Codex CLI with its own CODEX_HOME.
			Home:   Home{Dir: ".minimax", EnvVar: "CODEX_HOME"},
			Skills: Skills{Invocation: SkillsDollarMention, WorkspaceDir: ".minimax", HomeDir: "skills"},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "minimax-home", HostDirectory: "minimax", ContainerPath: "/root/.minimax"},
			},
		},
		"kimi": {
			ID: service.ProviderKimi, Label: "Kimi",
			Scopes:            []Scope{ScopeHost, ScopeProject},
			UnlocksOnboarding: true,
			Install: provisioning.CLISpec{
				Binary: "kimi", PackageName: "@moonshot-ai/kimi-code",
				Version: provisioning.MustCLIVersion("KIMI_CODE_VERSION"), InstallMode: provisioning.InstallWithImageRepair,
				VersionArgs: []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 8 * time.Minute, WaitTimeout: 5 * time.Minute,
			},
			Features: Features{
				Sessions: SessionFeatures{Resume: true, BindsInstructions: true},
				Handoff:  HandoffFeatures{NativeCompaction: true},
				Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks},
			},
			Auth: Auth{Methods: []SignInMethod{{
				ID: "subscription", Label: "Kimi Code subscription", Kind: AuthDeviceCode,
				Instructions: "Starts `kimi login` on the host. Sign in with your Kimi Code subscription using the displayed device code.",
				Login: LoginCommand{
					Args:         []string{"login"},
					URLPattern:   `https://www\.kimi\.com/code/authorize_device\S*`,
					CodePattern:  `[A-Z0-9]{4}-[A-Z0-9]{4,6}`,
					ReadyTimeout: 8 * time.Second, Timeout: 30 * time.Minute, CodeTTL: 29 * time.Minute,
				},
				Credentials: Credentials{Directory: "credentials", Refreshed: true},
			}}},
			// Print mode takes text only; `kimi acp` advertises image
			// prompts, so images would need an ACP protocol.
			Input:  InputSupport{},
			Home:   Home{Dir: ".kimi-code", EnvVar: "KIMI_CODE_HOME"},
			Skills: Skills{Invocation: SkillsInstructions},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "kimi-home", HostDirectory: "kimi", ContainerPath: "/root/.kimi-code"},
			},
		},
		"antigravity": {
			ID: service.ProviderAntigravity, Label: "Antigravity",
			Scopes: []Scope{ScopeHost, ScopeProject},
			Install: provisioning.CLISpec{
				Binary: "agy", Version: provisioning.MustCLIVersion("ANTIGRAVITY_CLI_VERSION"), InstallMode: provisioning.InstallWithScript,
				// The real script downloads the pinned release and checks its
				// SHA-512; any non-empty script satisfies the manifest here.
				InstallScript: "install the pinned agy release",
				VersionArgs:   []string{"--version"}, CheckVersion: true, ReportVersion: true,
				InstallTimeout: 8 * time.Minute, WaitTimeout: 5 * time.Minute,
			},
			Features: Features{
				Sessions: SessionFeatures{Resume: true},
				Turns:    TurnFeatures{PlanMode: true},
				Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks},
			},
			// The Gemini API key also needs "modelProvider": "gemini" in agy's
			// settings, which the adapter writes when LaunchContext.Method
			// names it. Remote offers only the Google account today.
			Auth: Auth{Methods: []SignInMethod{
				{
					ID: "google", Label: "Google account", Kind: AuthExternal,
					Instructions: "Open the project's Terminal application, run `agy`, and complete its sign-in flow.",
				},
				{
					ID: "gemini-api-key", Label: "Gemini API key", Kind: AuthAPIKey,
					Instructions: "Paste a Gemini API key.",
					Key:          KeyForm{Fields: []KeyField{{Label: "Gemini API key", EnvVar: "GEMINI_API_KEY", Secret: true}}},
				},
			}},
			// Its stream input takes text blocks only.
			Input: InputSupport{},
			// agy keeps its config, rules, and state under ~/.gemini.
			Home:   Home{Dir: ".gemini"},
			Skills: Skills{Invocation: SkillsInstructions},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "antigravity-home", HostDirectory: "antigravity", ContainerPath: "/root/.gemini/antigravity-cli"},
			},
		},
	}
}

// ptr returns a pointer to value.
func ptr(value float64) *float64 {
	return &value
}

// TestBuiltinHarnessesFitTheManifest checks that every shipped harness can be
// written as a valid manifest, and that exactly one is the default.
func TestBuiltinHarnessesFitTheManifest(t *testing.T) {
	defaults := 0
	for name, manifest := range builtinManifests() {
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
