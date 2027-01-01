package tests

import (
	"reflect"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// claudeProfile returns the provisioning profile Claude's factory registers
// for host.
func claudeProfile(t *testing.T, host service.HostEnvironment) provisioning.Profile {
	t.Helper()
	factory, err := claude.NewFactory(host)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Profiles()[0]
}

// The profile the bridge derives from Claude's manifest keeps Claude's
// provisioning policy: the npm CLI; its login, .credentials.json in the home
// and .claude.json beside it, copied into containers when they start and
// before every run, the newer copy winning, and back after each run, after
// the device an earlier Remote shared it with is removed; its home kept
// across container replacement; and its skills folder in the workspace.
func TestClaudeProfilePreservesClaudeProvisioningPolicy(t *testing.T) {
	want := provisioning.Profile{
		ID: "claude",
		CLI: provisioning.CLISpec{
			Name:               "Claude Code",
			ImageLabel:         "claude-code",
			Binary:             "claude",
			VersionArgs:        []string{"--version"},
			PackageName:        "@anthropic-ai/claude-code",
			Version:            provisioning.MustCLIVersion("CLAUDE_CODE_VERSION"),
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        provisioning.InstallWithNPM,
			InstallTimeout:     5 * time.Minute,
			WaitTimeout:        2 * time.Minute,
		},
		Credentials: provisioning.CredentialSpec{
			Name:         "claude",
			HostDir:      "/root/.claude",
			ContainerDir: "/root/.claude",
			Files: []provisioning.CredentialFile{
				{HostPath: "/root/.claude/.credentials.json", ContainerPath: "/root/.claude/.credentials.json", Mode: "600"},
				{HostPath: "/root/.claude.json", ContainerPath: "/root/.claude.json", Mode: "600"},
			},
			SeedOnLaunch: false,
		},
		PersistentState: []provisioning.PersistentDirectory{{
			Device: "claude-home", HostDirectory: "claude", ContainerPath: "/root/.claude",
		}},
		WorkspaceSkills: &provisioning.WorkspaceSkills{WorkspaceHome: "/workspace/.claude"},
	}
	if got := claudeProfile(t, service.HostEnvironment{Home: "/root"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("Claude's profile = %#v, want %#v", got, want)
	}

	// A server that moves the home with CLAUDE_CONFIG_DIR keeps .claude.json
	// inside it; containers keep their default home.
	moved := claudeProfile(t, service.HostEnvironment{Home: "/root", Environ: func() []string { return []string{"CLAUDE_CONFIG_DIR=/srv/claude"} }}).Credentials
	if moved.HostDir != "/srv/claude" || moved.Files[0].HostPath != "/srv/claude/.credentials.json" ||
		moved.Files[1].HostPath != "/srv/claude/.claude.json" || moved.Files[1].ContainerPath != "/root/.claude.json" {
		t.Fatalf("credentials of a moved home = %#v", moved)
	}
}

// Claude's descriptor is the one it always had: host and project runs, the
// managed code sign-in, onboarding, resume and fork, slash-command skills,
// application tools, and block streaming. It also links to where a Claude
// plan's limit resets are used.
func TestClaudeDescriptorKeepsItsPolicy(t *testing.T) {
	factory, err := claude.NewFactory(service.HostEnvironment{Home: "/root"})
	if err != nil {
		t.Fatal(err)
	}
	want := module.Descriptor{
		Options:             claude.Adapter{}.Manifest().Options,
		ID:                  service.ProviderClaude,
		Label:               "Claude",
		ExecutionScopes:     []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:                module.AuthManagedCode,
		AuthInstructions:    "Starts `claude auth login --claudeai` on the host. Sign in with your Anthropic subscription; credentials are shared with project containers.",
		SatisfiesAccessGate: true,
		Features: module.Features{
			Sessions:         module.SessionSupport{Resume: true, Fork: true},
			Skills:           module.SkillsSlashCommand,
			ApplicationTools: true, AppOverrides: true, CustomTools: true,
			StreamingPresentation: module.StreamingBlocks,
		},
		LimitResetGuide: &module.LimitResetGuide{
			Note:  "Use limit resets on claude.ai, signed in with this account.",
			URL:   "https://claude.ai/settings/usage",
			Label: "Check for resets",
		},
	}
	if got := factory.Descriptor(); !reflect.DeepEqual(got, want) {
		t.Fatalf("descriptor = %#v, want %#v", got, want)
	}
}
