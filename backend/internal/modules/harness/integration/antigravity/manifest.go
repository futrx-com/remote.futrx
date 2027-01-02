package antigravity

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// manifest describes agy to the platform: it runs on the host and in
// project containers; resumes conversations (it has no headless fork); has a
// plan mode; signs in with a Google account through Remote, which runs
// `agy login --no-browser` and copies the login into projects; lets users
// keep several saved accounts, each run with a HOME of its own; reads skills
// from the workspace's .agents/skills and its own folders, invoking selected
// ones as /<name> (https://antigravity.google/docs/skills); manages plugins;
// offers a timeout, its sandbox, a named agent, and extra folders as
// options; and follows the default compaction rules within agy's limit of
// maxMessageBytes in one message.
//
// Not claimed yet, and why:
//   - Quota: `agy usage --json` exists from 1.5.22, but its JSON is not
//     documented, so it waits for one real signed-in sample.
//   - MCP: agy documents no way to reference a secret from its MCP
//     configuration, and the platform never writes secrets to files.
//   - Input beyond text and skills: agy's stream input takes text blocks
//     only.
//   - Native compaction: agy has no headless compactor.
//   - Control over its own compaction: agy has no setting for it.
func manifest() adapter.Manifest {
	return adapter.Manifest{
		ID:                service.ProviderAntigravity,
		Label:             "Antigravity",
		Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		UnlocksOnboarding: true,
		Install:           cliSpec(),
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true},
			Turns:    adapter.TurnFeatures{PlanMode: true},
			Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           signInMethod,
			Label:        "Google account",
			Kind:         adapter.AuthPastedCode,
			Instructions: signInInstructions,
			// agy prints a Google link and reads the code the user pastes,
			// or the whole return address.
			Login: adapter.LoginCommand{Args: []string{"login", "--no-browser"}, URLPattern: loginURLPattern},
			Credentials: adapter.Credentials{
				Files: []string{loginFile, legacyLoginFile, sessionFile},
				// agy 1.5.30 still starts its updater if this is set to "1".
				Env: []string{fileLoginStorage, "AGY_CLI_DISABLE_AUTO_UPDATE=true"},
			},
			SavedAccounts: true,
		}}},
		// agy finds its home only in HOME, so each saved account runs with a
		// HOME of its own, sharing the user's settings, rules, plugins, and
		// skills.
		Home:  adapter.Home{ProjectScoped: true, Dir: homeDir, ViaHOME: true, Shared: sharedHomeEntries()},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsSlashCommand, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootCLIHome, Path: "antigravity-cli/" + skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: skillsDir},
			{Root: adapter.SkillRootCLIHome, Path: "config/" + skillsDir},
		}},
		Extensions: adapter.ExtensionSupport{Kinds: []adapter.ExtensionKind{adapter.ExtensionPlugin}},
		// No Tokenizer: Google's local tokenizer stops at Gemini 3, and
		// Gemini 4's tokens are counted only by its API.
		Compaction: adapter.Compaction{MaxMessageBytes: maxMessageBytes, Rules: compaction.DefaultRules()},
		Options: adapter.OptionSet{
			{Global: true, ID: optionPrintTimeout, Label: "Run timeout", Type: adapter.OptionChoice,
				Description: "Time limit for one agy print run (--print-timeout). Remote can still stop the run earlier.",
				Default:     []byte(`"` + printTimeout + `"`),
				Choices: []adapter.Choice{
					{Value: "30m", Label: "30 minutes"},
					{Value: "60m", Label: "1 hour"},
					{Value: "120m", Label: "2 hours"},
					{Value: printTimeout, Label: "4 hours"},
					{Value: "0", Label: "No agy time limit"},
				},
			},
			{
				Global: true, ID: optionSandbox, Label: "Sandbox", Type: adapter.OptionBool,
				Description: "Run terminal commands with agy's sandbox restrictions (--sandbox).",
			},
			{
				ID: optionAgent, Label: "Agent", Type: adapter.OptionString, SessionBound: true,
				Description: "Run the session as one of agy's named agents (--agent).",
			},
			{
				ID: optionAddDirs, Label: "Extra folders", Type: adapter.OptionList,
				Description: "Add folders to agy's workspace (--add-dir).",
			},
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device:        "antigravity-home",
			HostDirectory: "antigravity",
			ContainerPath: "/root/" + stateDirUnderHome,
		}},
	}
}

// sharedHomeEntries are the entries of agy's default home that every saved
// account's home links to: its configuration (rules, plugins, MCP servers,
// and skills), settings, skills, and global instructions.
func sharedHomeEntries() []string {
	return []string{"config", skillsDir, "antigravity-cli/" + skillsDir, "antigravity-cli/settings.json", "GEMINI.md", "AGENTS.md"}
}
