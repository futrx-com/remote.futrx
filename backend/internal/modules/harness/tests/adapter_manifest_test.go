package tests

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// adapterDeviceCodeManifest is a valid manifest shaped like Codex: a device-code
// login in a file that runs refresh, saved accounts in isolated homes, and a
// two-way session with background jobs.
func adapterDeviceCodeManifest() adapter.Manifest {
	return adapter.Manifest{
		ID:                "acme",
		Label:             "Acme",
		Scopes:            []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		UnlocksOnboarding: true,
		Install: provisioning.CLISpec{
			Binary: "acme", PackageName: "@acme/cli", Version: "1.2.3", InstallMode: provisioning.InstallWithNPM,
			InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
		},
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    adapter.TurnFeatures{PlanMode: true, Steering: true, BackgroundJobs: true, Interactions: true},
			Handoff:  adapter.HandoffFeatures{NativeCompaction: true},
			Platform: adapter.PlatformFeatures{ApplicationTools: true, Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           "subscription",
			Label:        "Acme subscription",
			Kind:         adapter.AuthDeviceCode,
			Instructions: "Starts `acme login --device-auth` on the host.",
			Login: adapter.LoginCommand{
				Args:        []string{"login", "--device-auth"},
				URLPattern:  `https://acme\.example/device`,
				CodePattern: `[A-Z0-9]{4}-[A-Z0-9]{5}`,
				Timeout:     16 * time.Minute,
				CodeTTL:     15 * time.Minute,
			},
			Credentials:   adapter.Credentials{Files: []string{"auth.json"}, AuthPolicy: adapter.FileOAuth(), StripEnv: []string{"ACME_API_KEY"}},
			SavedAccounts: true,
		}}},
		Home:  adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME", Shared: []string{"config.toml", "skills"}},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsDollarMention, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: ".acme/skills"},
			{Root: adapter.SkillRootCLIHome, Path: "skills"},
		}},
		PersistentState: []provisioning.PersistentDirectory{
			{Device: "acme-home", HostDirectory: "acme", ContainerPath: "/root/.acme"},
		},
	}
}

// adapterKeyMethod is a valid API-key sign-in method.
func adapterKeyMethod() adapter.SignInMethod {
	return adapter.SignInMethod{
		ID: "api-key", Label: "API key", Kind: adapter.AuthAPIKey, Instructions: "Paste a subscription key.",
		Key: adapter.KeyForm{
			CreateURL: "https://acme.example/keys", CreateLabel: "Get a key",
			Fields: []adapter.KeyField{{Label: "Acme key", EnvVar: "ACME_API_KEY", Secret: true}},
		},
		SavedAccounts: true,
	}
}

// adapterKeyManifest is a valid manifest signed in only with an API key.
func adapterKeyManifest() adapter.Manifest {
	manifest := adapterDeviceCodeManifest()
	manifest.Scopes = []adapter.Scope{adapter.ScopeProject}
	manifest.UnlocksOnboarding = false
	manifest.Auth = adapter.Auth{Methods: []adapter.SignInMethod{adapterKeyMethod()}}
	manifest.Home = adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME"}
	return manifest
}

// adapterFirst returns m's first sign-in method, for edits.
func adapterFirst(m *adapter.Manifest) *adapter.SignInMethod {
	return &m.Auth.Methods[0]
}

// TestAdapterManifestValidateAcceptsEveryAuthKind checks a valid manifest for each
// sign-in kind, for several methods at once, and for none.
func TestAdapterManifestValidateAcceptsEveryAuthKind(t *testing.T) {
	external := adapterDeviceCodeManifest()
	external.UnlocksOnboarding = false
	external.Auth = adapter.Auth{Methods: []adapter.SignInMethod{{
		ID: "browser", Label: "Acme account", Kind: adapter.AuthExternal, Instructions: "Run `acme` in the Terminal and sign in.",
	}}}
	external.Home = adapter.Home{Dir: ".acme"}

	pasted := adapterDeviceCodeManifest()
	adapterFirst(&pasted).Kind = adapter.AuthPastedCode
	adapterFirst(&pasted).Login = adapter.LoginCommand{
		Args: []string{"auth", "login"}, Env: []string{"ACME_FULL_LINK=1"},
		URLPattern: `https://acme\.example/oauth\S+`, ReadyTimeout: 15 * time.Second,
	}

	// A subscription login strips ACME_API_KEY, while the API-key method
	// sets it: each run uses one method.
	several := adapterDeviceCodeManifest()
	several.Auth.Methods = append(several.Auth.Methods, adapterKeyMethod(), adapter.SignInMethod{
		ID: "cloud", Label: "Acme on a cloud provider", Kind: adapter.AuthAPIKey, Instructions: "Enter your cloud credentials.",
		Key: adapter.KeyForm{
			Fields: []adapter.KeyField{{Label: "Region", EnvVar: "ACME_REGION"}, {Label: "Access token", EnvVar: "ACME_CLOUD_TOKEN", Secret: true}},
			Env:    []string{"ACME_USE_CLOUD=1"},
		},
	})

	none := adapterDeviceCodeManifest()
	none.UnlocksOnboarding = false
	none.Auth = adapter.Auth{}
	none.Home = adapter.Home{Dir: ".acme"}

	for name, manifest := range map[string]adapter.Manifest{
		"device-code": adapterDeviceCodeManifest(), "api-key": adapterKeyManifest(), "external": external,
		"pasted-code": pasted, "several methods": several, "no sign-in": none,
	} {
		if err := manifest.Validate(); err != nil {
			t.Errorf("%s: Validate() = %v, want nil", name, err)
		}
	}
}

// TestAdapterManifestValidateReportsEveryProblem checks that each broken rule is
// named in the ErrInvalidManifest.
func TestAdapterManifestValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		edit func(*adapter.Manifest)
		want string
	}{
		"bad id":   {func(m *adapter.Manifest) { m.ID = "Acme CLI" }, `ID "Acme CLI"`},
		"no label": {func(m *adapter.Manifest) { m.Label = " " }, "Label is required"},
		"reset guide without a note": {func(m *adapter.Manifest) {
			m.LimitResetGuide = &adapter.LimitResetGuide{URL: "https://acme.example/usage", Label: "Check"}
		}, "LimitResetGuide needs a Note"},
		"reset guide without a link": {func(m *adapter.Manifest) {
			m.LimitResetGuide = &adapter.LimitResetGuide{Note: "Used elsewhere."}
		}, "LimitResetGuide.URL"},
		"reset guide with a link for resets used here": {func(m *adapter.Manifest) {
			m.Features.Platform.Quota, m.Features.Platform.LimitResets = true, true
			m.LimitResetGuide = &adapter.LimitResetGuide{Note: "Used here.", URL: "https://acme.example/usage", Label: "Check"}
		}, "LimitResetGuide has a link"},
		"no scope":           {func(m *adapter.Manifest) { m.Scopes = nil }, "at least one scope"},
		"unknown scope":      {func(m *adapter.Manifest) { m.Scopes = []adapter.Scope{"cloud"} }, `unknown scope "cloud"`},
		"binary path":        {func(m *adapter.Manifest) { m.Install.Binary = "/usr/bin/acme" }, "plain command name"},
		"unpinned":           {func(m *adapter.Manifest) { m.Install.Version = "" }, "pin the CLI version"},
		"loose version":      {func(m *adapter.Manifest) { m.Install.Version = "latest" }, "as a semantic version"},
		"no install timeout": {func(m *adapter.Manifest) { m.Install.InstallTimeout = 0 }, "must be positive"},
		"no version args": {func(m *adapter.Manifest) {
			m.Install.CheckVersion, m.Install.VersionArgs = true, nil
		}, "VersionArgs are needed"},
		"npm without package": {func(m *adapter.Manifest) { m.Install.PackageName = "" }, "PackageName is needed"},
		"script without script": {func(m *adapter.Manifest) {
			m.Install.InstallMode = provisioning.InstallWithScript
		}, "InstallScript is needed"},
		"unknown install mode":    {func(m *adapter.Manifest) { m.Install.InstallMode = "brew" }, `unknown Install.InstallMode "brew"`},
		"fork without resume":     {func(m *adapter.Manifest) { m.Features.Sessions.Resume = false }, "Fork needs Sessions.Resume"},
		"checkpoint without fork": {func(m *adapter.Manifest) { m.Features.Sessions.Fork = false }, "ForkAtCheckpoint needs Sessions.Fork"},
		"probe without compaction": {func(m *adapter.Manifest) {
			m.Features.Handoff = adapter.HandoffFeatures{ProbeIncoming: true}
		}, "ProbeIncoming needs Handoff.NativeCompaction"},
		"unknown streaming": {func(m *adapter.Manifest) { m.Features.Platform.Streaming = "words" }, `unknown Platform.Streaming "words"`},

		"bad method id":       {func(m *adapter.Manifest) { adapterFirst(m).ID = "Sub Scription" }, "must be unique, lowercase"},
		"repeated method id":  {func(m *adapter.Manifest) { m.Auth.Methods = append(m.Auth.Methods, m.Auth.Methods[0]) }, "must be unique, lowercase"},
		"no instructions":     {func(m *adapter.Manifest) { adapterFirst(m).Instructions = "" }, "needs a Label and Instructions"},
		"no login args":       {func(m *adapter.Manifest) { adapterFirst(m).Login.Args = nil }, "needs Login.Args"},
		"bad login env":       {func(m *adapter.Manifest) { adapterFirst(m).Login.Env = []string{"NOPE"} }, `Login.Env entry "NOPE"`},
		"bad url pattern":     {func(m *adapter.Manifest) { adapterFirst(m).Login.URLPattern = "(" }, "Login.URLPattern"},
		"no code pattern":     {func(m *adapter.Manifest) { adapterFirst(m).Login.CodePattern = "" }, "needs Login.CodePattern"},
		"code outlives login": {func(m *adapter.Manifest) { adapterFirst(m).Login.CodeTTL = time.Hour }, "CodeTTL must be shorter"},
		"negative timeout":    {func(m *adapter.Manifest) { adapterFirst(m).Login.Timeout = -time.Second }, "cannot be negative"},
		"no credentials":      {func(m *adapter.Manifest) { adapterFirst(m).Credentials.Files = nil }, "needs Credentials.Files"},
		"escaping file":       {func(m *adapter.Manifest) { adapterFirst(m).Credentials.Files = []string{"../auth.json"} }, "relative to the CLI home"},
		"bad strip name":      {func(m *adapter.Manifest) { adapterFirst(m).Credentials.StripEnv = []string{"NOT-A-NAME"} }, "not a variable name"},
		"key form on login":   {func(m *adapter.Manifest) { adapterFirst(m).Key = adapterKeyMethod().Key }, "has no key form"},
		"unknown auth kind":   {func(m *adapter.Manifest) { adapterFirst(m).Kind = "magic" }, `unknown kind "magic"`},
		"external gate": {func(m *adapter.Manifest) {
			m.Auth = adapter.Auth{Methods: []adapter.SignInMethod{{ID: "browser", Label: "Acme", Kind: adapter.AuthExternal, Instructions: "Sign in."}}}
		}, "UnlocksOnboarding needs a sign-in method the platform manages"},
		"external accounts": {func(m *adapter.Manifest) {
			m.UnlocksOnboarding = false
			m.Auth = adapter.Auth{Methods: []adapter.SignInMethod{{ID: "browser", Label: "Acme", Kind: adapter.AuthExternal, Instructions: "Sign in.", SavedAccounts: true}}}
		}, "an external method has no login command or saved accounts"},

		"key without fields":   {func(m *adapter.Manifest) { *m = adapterKeyManifest(); adapterFirst(m).Key.Fields = nil }, "needs at least one Key field"},
		"key without variable": {func(m *adapter.Manifest) { *m = adapterKeyManifest(); adapterFirst(m).Key.Fields[0].EnvVar = "" }, "needs a label and its own variable"},
		"key variable stripped": {func(m *adapter.Manifest) {
			*m = adapterKeyManifest()
			adapterFirst(m).Credentials.StripEnv = []string{"ACME_API_KEY"}
		}, "needs a label and its own variable"},
		"key page not https": {func(m *adapter.Manifest) {
			*m = adapterKeyManifest()
			adapterFirst(m).Key.CreateURL = "http://acme.example"
		}, "absolute HTTPS link with a CreateLabel"},
		"key link without label": {func(m *adapter.Manifest) { *m = adapterKeyManifest(); adapterFirst(m).Key.CreateLabel = "" }, "absolute HTTPS link with a CreateLabel"},
		"bad key env":            {func(m *adapter.Manifest) { *m = adapterKeyManifest(); adapterFirst(m).Key.Env = []string{"NOPE"} }, `Key.Env entry "NOPE"`},
		"key with files": {func(m *adapter.Manifest) {
			*m = adapterKeyManifest()
			adapterFirst(m).Credentials.Files = []string{"key"}
		}, "keeps no credential files"},

		"absolute home":        {func(m *adapter.Manifest) { m.Home.Dir = "/root/.acme" }, "Home.Dir"},
		"accounts without var": {func(m *adapter.Manifest) { m.Home.EnvVar, m.Home.Shared = "", nil }, "need Home.EnvVar"},
		"shared without var":   {func(m *adapter.Manifest) { m.Home.EnvVar, adapterFirst(m).SavedAccounts = "", false }, "Home.Shared needs Home.EnvVar"},
		"beside in a folder":   {func(m *adapter.Manifest) { m.Home.Beside = []string{"state/.acme.json"} }, `Home.Beside entry "state/.acme.json" must be a plain file name`},
		"beside without var": {func(m *adapter.Manifest) {
			m.Home.EnvVar, m.Home.Shared, m.Home.Beside, adapterFirst(m).SavedAccounts = "", nil, []string{".acme.json"}, false
		}, "Home.Beside needs Home.EnvVar"},
		"seed without files": {func(m *adapter.Manifest) {
			*m = adapterKeyManifest()
			adapterFirst(m).Credentials.SeedOnLaunch = true
		}, "SeedOnLaunch needs credential files"},

		"text as an input kind": {func(m *adapter.Manifest) { m.Input.Parts = []adapter.PartKind{adapter.PartText} }, "unknown, repeated, or text kind"},
		"bad media type": {func(m *adapter.Manifest) {
			m.Input = adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartImage}, MediaTypes: []string{"png"}}
		}, `"png" is not a media type`},
		"negative input cap":    {func(m *adapter.Manifest) { m.Input.MaxBytes = -1 }, "MaxBytes cannot be negative"},
		"commands without part": {func(m *adapter.Manifest) { m.Input.Commands = []string{"compact"} }, "needs PartCommand"},
		"slash command": {func(m *adapter.Manifest) {
			m.Input = adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartCommand}, Commands: []string{"/compact"}}
		}, "without its slash"},

		"unknown skills": {func(m *adapter.Manifest) { m.Skills.Invocation = "@mention" }, `unknown Skills.Invocation "@mention"`},
		"folders without skills": {func(m *adapter.Manifest) {
			m.Skills.Invocation = adapter.SkillsNone
		}, "Skills folders and PartSkill input need a skill invocation"},
		"unknown mcp transport": {func(m *adapter.Manifest) { m.MCP.Transports = []adapter.MCPTransport{"grpc"} }, `unknown or repeated transport "grpc"`},
		"repeated mcp transport": {func(m *adapter.Manifest) {
			m.MCP.Transports = []adapter.MCPTransport{adapter.MCPStdio, adapter.MCPStdio}
		}, `unknown or repeated transport "stdio"`},
		"unknown extension kind": {func(m *adapter.Manifest) { m.Extensions.Kinds = []adapter.ExtensionKind{"theme"} }, `unknown or repeated kind "theme"`},
		"absolute skills folder": {func(m *adapter.Manifest) { m.Skills.Folders[1].Path = "/root/.acme/skills" }, "must be relative to its root"},
		"unknown skills root":    {func(m *adapter.Manifest) { m.Skills.Folders[1].Root = "disk" }, `unknown root "disk"`},
		"no workspace skills":    {func(m *adapter.Manifest) { m.Skills.Folders = m.Skills.Folders[1:] }, "needs a workspace folder"},
		"unlinkable folder":      {func(m *adapter.Manifest) { m.Skills.Folders[0].Path = ".acme/agents" }, `must be named "skills"`},
		"skills without input":   {func(m *adapter.Manifest) { m.Input.Parts = nil }, "takes PartSkill input"},
		"bad persistent folder":  {func(m *adapter.Manifest) { m.PersistentState[0].ContainerPath = "relative" }, "persistent state"},
	}
	for name, tc := range cases {
		manifest := adapterDeviceCodeManifest()
		tc.edit(&manifest)
		err := manifest.Validate()
		if !errors.Is(err, adapter.ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}
}
