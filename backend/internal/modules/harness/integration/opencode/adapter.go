// Package opencode runs OpenCode over the Agent Client Protocol.
package opencode

import (
	"context"
	_ "embed"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/nativeauth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Adapter runs OpenCode using one assigned provider per CLI home.
type Adapter struct{ nativeauth.Accounts }

// Manifest keeps sessions with the project and the current account assignment.
func (Adapter) Manifest() adapter.Manifest {
	method := nativeauth.Method("opencode", "https://opencode.ai/docs/providers/",
		"Enter `provider:key` or paste one API key or OpenAI OAuth entry from `opencode auth export` (a one-item array) or the legacy `auth.json`. Use a dedicated login so only Remote renews it.")
	method.Credentials.Env = []string{"OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_PROJECT_CONFIG=1"}
	return adapter.Manifest{
		ID:     service.ProviderOpenCode,
		Label:  "OpenCode",
		Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Name:        "OpenCode",
			ImageLabel:  "opencode",
			Binary:      "opencode",
			VersionArgs: []string{"--version"},
			// Keep the v1 npm install directory. Installing @opencode/cli
			// beside it fails with EEXIST on the shared opencode binary.
			PackageName:        "opencode-ai@npm:@opencode/cli",
			Version:            provisioning.MustCLIVersion("OPENCODE_VERSION"),
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        provisioning.InstallWithNPM,
			InstallTimeout:     5 * time.Minute,
			WaitTimeout:        2 * time.Minute,
		},
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true},
			Turns:    adapter.TurnFeatures{PlanMode: true, Interactions: true},
			Platform: adapter.PlatformFeatures{Streaming: adapter.StreamBlocks},
		},
		Auth:            adapter.Auth{Methods: []adapter.SignInMethod{method}},
		Home:            adapter.Home{Dir: ".local/share/opencode", EnvVar: "XDG_DATA_HOME", ProjectScoped: true},
		PersistentState: []provisioning.PersistentDirectory{{Device: "opencode-data", HostDirectory: "opencode", ContainerPath: "/root/.local/share/opencode"}},
		Input:           adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill}},
		Skills: adapter.Skills{Invocation: adapter.SkillsInstructions, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootWorkspace, Path: ".opencode/skills"},
			{Root: adapter.SkillRootUserHome, Path: ".config/opencode/skills"},
		}},
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules()},
	}
}

// Prepare uses the runner's resolved directory for ACP's absolute cwd.
func (Adapter) Prepare(_ context.Context, run adapter.Run, login adapter.Login) (adapter.Preparation, error) {
	run.Request.Cwd = login.Machine.WorkDir()
	return adapter.Preparation{Run: run}, nil
}

//go:embed sync-login.cjs
var syncLogin string

// Launch keeps user input and credentials off the command line. The helper
// reads the private account file before ACP opens the session database.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if run.ModelProvider == "" {
		return adapter.LaunchSpec{Args: []string{"acp"}}, nil
	}
	// Pass the script as an argument so stdin remains available for ACP.
	const start = `node --no-warnings -e "$1" "$2" && exec opencode acp`
	return adapter.LaunchSpec{
		Program: "sh",
		Args:    []string{"-c", start, "opencode", syncLogin, run.ModelProvider},
		Env: []string{
			`OPENCODE_CONFIG_CONTENT={"enabled_providers":["` + run.ModelProvider + `"]}`,
			"XDG_CONFIG_HOME=" + at.Home + "/config",
			"XDG_STATE_HOME=" + at.Home + "/state",
		},
	}, nil
}

// NewProtocol starts a fresh ACP client for this turn.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &protocol{run: run, pending: make(map[string]permission)}
}

// ClassifyFailure recognizes CLI failures outside the ACP stream.
func (Adapter) ClassifyFailure(f adapter.Failure) error {
	if strings.Contains(f.Stderr, "auth_required") {
		return adapter.ErrNotSignedIn
	}
	return nil
}

// Capabilities lists configured provider/model IDs, keeping Auto available
// when the CLI has not yet been provisioned.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	caps := service.Capabilities{Provider: service.ProviderOpenCode,
		Label:       "OpenCode",
		Source:      service.CapabilitySourceFallback,
		Modes:       service.ProviderModes(true),
		DefaultMode: service.RunModeDefault}
	var models []service.ModelCapability
	var err error
	if login.Machine != nil {
		var data []byte
		// v2 lists all providers. Keep discovery inside the temporary
		// account home and let the standalone server exit with the probe.
		data, err = login.Machine.Output(ctx, "models", "--standalone")
		if err == nil {
			seen := map[string]bool{}
			for _, line := range strings.Split(string(data), "\n") {
				id := strings.TrimSpace(line)
				provider, model, ok := strings.Cut(id, "/")
				if !ok || (login.ModelProvider != "" && provider != login.ModelProvider) || provider == "" || model == "" || len(strings.Fields(id)) != 1 || seen[id] {
					continue
				}
				seen[id] = true
				models = append(models, service.ModelCapability{ID: id, Label: id})
			}
		}
	}
	if len(models) > 0 {
		caps.Source = service.CapabilitySourceLive
	} else {
		caps.Warning = "OpenCode models unavailable. Using the configured default."
	}
	caps.Models = service.WithAutoModel(models, "OpenCode default model")
	return caps, err
}

// SessionFiles returns no file-only proof for a session in OpenCode's SQLite database.
func (Adapter) SessionFiles(string) []string { return nil }
