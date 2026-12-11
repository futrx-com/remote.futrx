package tests

import (
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// adapterBuiltinManifests writes each harness Remote ships today as a Manifest,
// with the values in its integration/<name>/factory.go and profile.go, or,
// for Claude and Kimi, which run on the adapter, takes their own. It proves
// the contract can express all of them.
func adapterBuiltinManifests() map[string]adapter.Manifest {
	return map[string]adapter.Manifest{
		// Claude runs on the adapter; this is its own manifest.
		"claude": claude.Adapter{}.Manifest(),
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
			Home: adapter.Home{Dir: ".codex", EnvVar: "CODEX_HOME", Shared: []string{"AGENTS.md", "config.toml", "skills"}},
			// Codex reads the project's .agents/skills itself.
			Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{
				{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
				{Root: adapter.SkillRootCLIHome, Path: "skills"},
				{Root: adapter.SkillRootUserHome, Path: adapter.ProjectSkillsFolder},
			}},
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
			Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder}}},
			PersistentState: []provisioning.PersistentDirectory{
				{Device: "minimax-home", HostDirectory: "minimax", ContainerPath: "/root/.minimax"},
			},
		},
		// Kimi runs on the adapter; this is its own manifest.
		"kimi": kimi.Adapter{}.Manifest(),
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
			// Its stream input takes text blocks, which invoke skills.
			Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
			// agy keeps its config, rules, and state under ~/.gemini.
			Home: adapter.Home{Dir: ".gemini"},
			Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, Folders: []adapter.SkillFolder{
				{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
				{Root: adapter.SkillRootCLIHome, Path: "config/skills"},
			}},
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
