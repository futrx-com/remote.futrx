package adapter

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// deviceCodeManifest is a valid manifest shaped like Codex: a device-code
// login in a file that runs refresh, saved accounts in isolated homes, and a
// two-way session with background jobs.
func deviceCodeManifest() Manifest {
	return Manifest{
		ID:                "acme",
		Label:             "Acme",
		Scopes:            []Scope{ScopeHost, ScopeProject},
		UnlocksOnboarding: true,
		Install: provisioning.CLISpec{
			Binary: "acme", PackageName: "@acme/cli", Version: "1.2.3", InstallMode: provisioning.InstallWithNPM,
			InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
		},
		Features: Features{
			Sessions: SessionFeatures{Resume: true, Fork: true, ForkAtCheckpoint: true},
			Turns:    TurnFeatures{PlanMode: true, Steering: true, BackgroundJobs: true, Interactions: true},
			Handoff:  HandoffFeatures{NativeCompaction: true},
			Platform: PlatformFeatures{ApplicationTools: true, Streaming: StreamBlocks},
		},
		Auth: Auth{Methods: []SignInMethod{{
			ID:           "subscription",
			Label:        "Acme subscription",
			Kind:         AuthDeviceCode,
			Instructions: "Starts `acme login --device-auth` on the host.",
			Login: LoginCommand{
				Args:        []string{"login", "--device-auth"},
				URLPattern:  `https://acme\.example/device`,
				CodePattern: `[A-Z0-9]{4}-[A-Z0-9]{5}`,
				Timeout:     16 * time.Minute,
				CodeTTL:     15 * time.Minute,
			},
			Credentials:   Credentials{Files: []string{"auth.json"}, Refreshed: true, StripEnv: []string{"ACME_API_KEY"}},
			SavedAccounts: true,
		}}},
		Home:   Home{Dir: ".acme", EnvVar: "ACME_HOME", Shared: []string{"config.toml", "skills"}},
		Skills: Skills{Invocation: SkillsDollarMention, WorkspaceDir: ".acme", HomeDir: "skills"},
		PersistentState: []provisioning.PersistentDirectory{
			{Device: "acme-home", HostDirectory: "acme", ContainerPath: "/root/.acme"},
		},
	}
}

// keyMethod is a valid API-key sign-in method.
func keyMethod() SignInMethod {
	return SignInMethod{
		ID: "api-key", Label: "API key", Kind: AuthAPIKey, Instructions: "Paste a subscription key.",
		Key: KeyForm{
			CreateURL: "https://acme.example/keys", CreateLabel: "Get a key",
			Fields: []KeyField{{Label: "Acme key", EnvVar: "ACME_API_KEY", Secret: true}},
		},
		SavedAccounts: true,
	}
}

// keyManifest is a valid manifest signed in only with an API key.
func keyManifest() Manifest {
	manifest := deviceCodeManifest()
	manifest.Scopes = []Scope{ScopeProject}
	manifest.UnlocksOnboarding = false
	manifest.Auth = Auth{Methods: []SignInMethod{keyMethod()}}
	manifest.Home = Home{Dir: ".acme", EnvVar: "ACME_HOME"}
	return manifest
}

// first returns m's first sign-in method, for edits.
func first(m *Manifest) *SignInMethod {
	return &m.Auth.Methods[0]
}

// TestManifestValidateAcceptsEveryAuthKind checks a valid manifest for each
// sign-in kind, for several methods at once, and for none.
func TestManifestValidateAcceptsEveryAuthKind(t *testing.T) {
	external := deviceCodeManifest()
	external.UnlocksOnboarding = false
	external.Auth = Auth{Methods: []SignInMethod{{
		ID: "browser", Label: "Acme account", Kind: AuthExternal, Instructions: "Run `acme` in the Terminal and sign in.",
	}}}
	external.Home = Home{Dir: ".acme"}

	pasted := deviceCodeManifest()
	first(&pasted).Kind = AuthPastedCode
	first(&pasted).Login = LoginCommand{
		Args: []string{"auth", "login"}, Env: []string{"ACME_FULL_LINK=1"},
		URLPattern: `https://acme\.example/oauth\S+`, ReadyTimeout: 15 * time.Second,
	}

	// A subscription login strips ACME_API_KEY, while the API-key method
	// sets it: each run uses one method.
	several := deviceCodeManifest()
	several.Auth.Methods = append(several.Auth.Methods, keyMethod(), SignInMethod{
		ID: "cloud", Label: "Acme on a cloud provider", Kind: AuthAPIKey, Instructions: "Enter your cloud credentials.",
		Key: KeyForm{
			Fields: []KeyField{{Label: "Region", EnvVar: "ACME_REGION"}, {Label: "Access token", EnvVar: "ACME_CLOUD_TOKEN", Secret: true}},
			Env:    []string{"ACME_USE_CLOUD=1"},
		},
	})

	none := deviceCodeManifest()
	none.UnlocksOnboarding = false
	none.Auth = Auth{}
	none.Home = Home{Dir: ".acme"}

	for name, manifest := range map[string]Manifest{
		"device-code": deviceCodeManifest(), "api-key": keyManifest(), "external": external,
		"pasted-code": pasted, "several methods": several, "no sign-in": none,
	} {
		if err := manifest.Validate(); err != nil {
			t.Errorf("%s: Validate() = %v, want nil", name, err)
		}
	}
}

// TestManifestValidateReportsEveryProblem checks that each broken rule is
// named in the ErrInvalidManifest.
func TestManifestValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		edit func(*Manifest)
		want string
	}{
		"bad id":             {func(m *Manifest) { m.ID = "Acme CLI" }, `ID "Acme CLI"`},
		"no label":           {func(m *Manifest) { m.Label = " " }, "Label is required"},
		"no scope":           {func(m *Manifest) { m.Scopes = nil }, "at least one scope"},
		"unknown scope":      {func(m *Manifest) { m.Scopes = []Scope{"cloud"} }, `unknown scope "cloud"`},
		"binary path":        {func(m *Manifest) { m.Install.Binary = "/usr/bin/acme" }, "plain command name"},
		"unpinned":           {func(m *Manifest) { m.Install.Version = "" }, "pin the CLI version"},
		"loose version":      {func(m *Manifest) { m.Install.Version = "latest" }, "as a semantic version"},
		"no install timeout": {func(m *Manifest) { m.Install.InstallTimeout = 0 }, "must be positive"},
		"no version args": {func(m *Manifest) {
			m.Install.CheckVersion, m.Install.VersionArgs = true, nil
		}, "VersionArgs are needed"},
		"npm without package": {func(m *Manifest) { m.Install.PackageName = "" }, "PackageName is needed"},
		"script without script": {func(m *Manifest) {
			m.Install.InstallMode = provisioning.InstallWithScript
		}, "InstallScript is needed"},
		"unknown install mode":    {func(m *Manifest) { m.Install.InstallMode = "brew" }, `unknown Install.InstallMode "brew"`},
		"fork without resume":     {func(m *Manifest) { m.Features.Sessions.Resume = false }, "Fork needs Sessions.Resume"},
		"checkpoint without fork": {func(m *Manifest) { m.Features.Sessions.Fork = false }, "ForkAtCheckpoint needs Sessions.Fork"},
		"probe without compaction": {func(m *Manifest) {
			m.Features.Handoff = HandoffFeatures{ProbeIncoming: true}
		}, "ProbeIncoming needs Handoff.NativeCompaction"},
		"unknown streaming": {func(m *Manifest) { m.Features.Platform.Streaming = "words" }, `unknown Platform.Streaming "words"`},

		"bad method id":       {func(m *Manifest) { first(m).ID = "Sub Scription" }, "must be unique, lowercase"},
		"repeated method id":  {func(m *Manifest) { m.Auth.Methods = append(m.Auth.Methods, m.Auth.Methods[0]) }, "must be unique, lowercase"},
		"no instructions":     {func(m *Manifest) { first(m).Instructions = "" }, "needs a Label and Instructions"},
		"no login args":       {func(m *Manifest) { first(m).Login.Args = nil }, "needs Login.Args"},
		"bad login env":       {func(m *Manifest) { first(m).Login.Env = []string{"NOPE"} }, `Login.Env entry "NOPE"`},
		"bad url pattern":     {func(m *Manifest) { first(m).Login.URLPattern = "(" }, "Login.URLPattern"},
		"no code pattern":     {func(m *Manifest) { first(m).Login.CodePattern = "" }, "needs Login.CodePattern"},
		"code outlives login": {func(m *Manifest) { first(m).Login.CodeTTL = time.Hour }, "CodeTTL must be shorter"},
		"negative timeout":    {func(m *Manifest) { first(m).Login.Timeout = -time.Second }, "cannot be negative"},
		"no credentials":      {func(m *Manifest) { first(m).Credentials.Files = nil }, "needs Credentials.Files"},
		"escaping file":       {func(m *Manifest) { first(m).Credentials.Files = []string{"../auth.json"} }, "relative to the CLI home"},
		"bad strip name":      {func(m *Manifest) { first(m).Credentials.StripEnv = []string{"NOT-A-NAME"} }, "not a variable name"},
		"key form on login":   {func(m *Manifest) { first(m).Key = keyMethod().Key }, "has no key form"},
		"unknown auth kind":   {func(m *Manifest) { first(m).Kind = "magic" }, `unknown kind "magic"`},
		"external gate": {func(m *Manifest) {
			m.Auth = Auth{Methods: []SignInMethod{{ID: "browser", Label: "Acme", Kind: AuthExternal, Instructions: "Sign in."}}}
		}, "UnlocksOnboarding needs a sign-in method the platform manages"},
		"external accounts": {func(m *Manifest) {
			m.UnlocksOnboarding = false
			m.Auth = Auth{Methods: []SignInMethod{{ID: "browser", Label: "Acme", Kind: AuthExternal, Instructions: "Sign in.", SavedAccounts: true}}}
		}, "an external method has no login command or saved accounts"},

		"key without fields":     {func(m *Manifest) { *m = keyManifest(); first(m).Key.Fields = nil }, "needs at least one Key field"},
		"key without variable":   {func(m *Manifest) { *m = keyManifest(); first(m).Key.Fields[0].EnvVar = "" }, "needs a label and its own variable"},
		"key variable stripped":  {func(m *Manifest) { *m = keyManifest(); first(m).Credentials.StripEnv = []string{"ACME_API_KEY"} }, "needs a label and its own variable"},
		"key page not https":     {func(m *Manifest) { *m = keyManifest(); first(m).Key.CreateURL = "http://acme.example" }, "absolute HTTPS link with a CreateLabel"},
		"key link without label": {func(m *Manifest) { *m = keyManifest(); first(m).Key.CreateLabel = "" }, "absolute HTTPS link with a CreateLabel"},
		"bad key env":            {func(m *Manifest) { *m = keyManifest(); first(m).Key.Env = []string{"NOPE"} }, `Key.Env entry "NOPE"`},
		"key with files":         {func(m *Manifest) { *m = keyManifest(); first(m).Credentials.Files = []string{"key"} }, "keeps no credential files"},

		"absolute home":        {func(m *Manifest) { m.Home.Dir = "/root/.acme" }, "Home.Dir"},
		"accounts without var": {func(m *Manifest) { m.Home.EnvVar, m.Home.Shared = "", nil }, "need Home.EnvVar"},
		"shared without var":   {func(m *Manifest) { m.Home.EnvVar, first(m).SavedAccounts = "", false }, "Home.Shared needs Home.EnvVar"},

		"text as an input kind": {func(m *Manifest) { m.Input.Parts = []PartKind{PartText} }, "unknown, repeated, or text kind"},
		"bad media type":        {func(m *Manifest) { m.Input = InputSupport{Parts: []PartKind{PartImage}, MediaTypes: []string{"png"}} }, `"png" is not a media type`},
		"negative input cap":    {func(m *Manifest) { m.Input.MaxBytes = -1 }, "MaxBytes cannot be negative"},
		"commands without part": {func(m *Manifest) { m.Input.Commands = []string{"compact"} }, "needs PartCommand"},
		"slash command": {func(m *Manifest) {
			m.Input = InputSupport{Parts: []PartKind{PartCommand}, Commands: []string{"/compact"}}
		}, "without its slash"},

		"unknown skills": {func(m *Manifest) { m.Skills.Invocation = "@mention" }, `unknown Skills.Invocation "@mention"`},
		"folders without skills": {func(m *Manifest) {
			m.Skills.Invocation = SkillsNone
		}, "Skills folders need a skill invocation"},
		"unknown mcp transport":  {func(m *Manifest) { m.MCP.Transports = []MCPTransport{"grpc"} }, `unknown or repeated transport "grpc"`},
		"repeated mcp transport": {func(m *Manifest) { m.MCP.Transports = []MCPTransport{MCPStdio, MCPStdio} }, `unknown or repeated transport "stdio"`},
		"unknown extension kind": {func(m *Manifest) { m.Extensions.Kinds = []ExtensionKind{"theme"} }, `unknown or repeated kind "theme"`},
		"relative legacy root":   {func(m *Manifest) { m.Skills.LegacyRoots = []string{"skills"} }, "clean absolute path"},
		"absolute skills home":   {func(m *Manifest) { m.Skills.HomeDir = "/root/.acme/skills" }, "Skills.HomeDir"},
		"bad persistent folder":  {func(m *Manifest) { m.PersistentState[0].ContainerPath = "relative" }, "persistent state"},
	}
	for name, tc := range cases {
		manifest := deviceCodeManifest()
		tc.edit(&manifest)
		err := manifest.Validate()
		if !errors.Is(err, ErrInvalidManifest) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidManifest naming %q", name, err, tc.want)
		}
	}
}
