// Package opencode runs OpenCode over the Agent Client Protocol.
package opencode

import (
	"context"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Adapter translates between Remote and one OpenCode process per turn.
type Adapter struct{}

// Manifest keeps OpenCode's session database and external login local to
// each project. No host provider credentials are copied into a project.
func (Adapter) Manifest() adapter.Manifest {
	return adapter.Manifest{
		ID:     service.ProviderOpenCode,
		Label:  "OpenCode",
		Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Name:               "OpenCode",
			ImageLabel:         "opencode",
			Binary:             "opencode",
			VersionArgs:        []string{"--version"},
			PackageName:        "opencode-ai",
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
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID:           "external",
			Label:        "OpenCode provider",
			Kind:         adapter.AuthExternal,
			Instructions: "Run `opencode auth login` in the project terminal for project chats or on the host for loose chats.",
		}}},
		Home:            adapter.Home{Dir: ".local/share/opencode"},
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

// Launch keeps user input off the command line.
func (Adapter) Launch(adapter.Run, adapter.LaunchContext) (adapter.LaunchSpec, error) {
	return adapter.LaunchSpec{Args: []string{"acp"}, Env: []string{"OPENCODE_DISABLE_AUTOUPDATE=1"}}, nil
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
		data, err = login.Machine.Output(ctx, "models")
		if err == nil {
			seen := map[string]bool{}
			for _, line := range strings.Split(string(data), "\n") {
				id := strings.TrimSpace(line)
				provider, model, ok := strings.Cut(id, "/")
				if !ok || provider == "" || model == "" || len(strings.Fields(id)) != 1 || seen[id] {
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
