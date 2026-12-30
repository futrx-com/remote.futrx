// Package pi runs the Pi coding agent via its JSONL RPC interface.
package pi

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/nativeauth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Adapter runs Pi using one assigned provider per CLI home.
type Adapter struct{ nativeauth.Accounts }

// Manifest keeps sessions with the project and the current account assignment.
func (Adapter) Manifest() adapter.Manifest {
	return adapter.Manifest{
		ID:     service.ProviderPi,
		Label:  "Pi",
		Scopes: []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Name:               "Pi",
			ImageLabel:         "pi",
			Binary:             "pi",
			VersionArgs:        []string{"--version"},
			PackageName:        "@earendil-works/pi-coding-agent",
			Version:            provisioning.MustCLIVersion("PI_CODING_AGENT_VERSION"),
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        provisioning.InstallWithNPM,
			InstallTimeout:     5 * time.Minute,
			WaitTimeout:        2 * time.Minute,
		},
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true},
			Platform: adapter.PlatformFeatures{AppOverrides: true, Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{
			nativeauth.Method("pi", "https://pi.dev/docs/providers",
				"Enter `provider:key` or paste a single `openai-codex` OAuth entry from Pi’s `auth.json`, including its outer braces. Use a dedicated login so only Remote renews it."),
		}},
		Home: adapter.Home{Dir: ".pi/agent", EnvVar: "PI_CODING_AGENT_DIR", ProjectScoped: true},
		PersistentState: []provisioning.PersistentDirectory{{
			Device: "pi-home", HostDirectory: "pi", ContainerPath: "/root/.pi/agent",
		}},
		Input: adapter.InputSupport{Parts: []adapter.PartKind{adapter.PartSkill, adapter.PartImage}, MediaTypes: []string{"image/png", "image/jpeg", "image/webp", "image/gif"}},
		Skills: adapter.Skills{Invocation: adapter.SkillsInstructions, Folders: []adapter.SkillFolder{
			{Root: adapter.SkillRootWorkspace, Path: adapter.ProjectSkillsFolder},
			{Root: adapter.SkillRootCLIHome, Path: "skills"},
		}},
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules()},
	}
}

// rpcArgs keeps model discovery and turns on the same built-in providers.
// Leave trust-gated project configuration and interactive extensions off.
func rpcArgs() []string {
	return []string{"--mode", "rpc", "--offline", "--no-approve", "--no-extensions", "--no-mcp"}
}

// Launch accepts only full native session IDs. Pi also accepts arbitrary
// files and partial matches on --session, which Remote never requests.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	args := rpcArgs()
	var files []adapter.TempFile
	if o := run.Request.Overrides; o != nil {
		if len(o.Tools) > 0 || run.Request.ResumeID != "" {
			return adapter.LaunchSpec{}, adapter.ErrInvalidInput
		}
		args = append(args, "--no-tools", "--no-skills", "--no-context-files", "--no-prompt-templates", "--no-session")
		// Pi interprets an existing path as a prompt file. Keep app text
		// out of argv and suppress automatic APPEND_SYSTEM.md discovery.
		files = []adapter.TempFile{{Name: "prompt.md", Content: []byte(o.SystemPrompt)}, {Name: "empty.md", Content: []byte{}}}
		args = append(args, "--system-prompt", at.TempDir+"/prompt.md", "--append-system-prompt", at.TempDir+"/empty.md")
	}
	if run.ModelProvider != "" {
		// Pi requires --model with --provider. A scoped list supports Auto too.
		args = append(args, "--models", run.ModelProvider+"/*")
	}
	if id := run.Request.ResumeID; id != "" {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.String() != id {
			return adapter.LaunchSpec{}, service.ErrSessionNotFound
		}
		args = append(args, "--session", id)
	}
	if at.Scope == adapter.ScopeProject && run.Request.Overrides == nil {
		// Remote supplies the workspace guidance and the selected skills.
		args = append(args, "--no-context-files")
		if len(run.Message.Skills()) > 0 {
			args = append(args, "--skill", adapter.ProjectSkillsFolder)
		}
	}
	return adapter.LaunchSpec{Args: args, TempFiles: files}, nil
}

// NewProtocol starts a fresh client for each user turn.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &protocol{run: run}
}

// ClassifyFailure recognizes CLI errors emitted before RPC startup.
func (Adapter) ClassifyFailure(f adapter.Failure) error {
	if id := f.Run.Request.ResumeID; id != "" && !f.Started && strings.Contains(f.Stderr, "No session found matching '"+id+"'") {
		return service.ErrSessionNotFound
	}
	return nil
}

// Capabilities asks Pi for models with usable credentials only, without
// creating a session. No provider URLs, keys or headers enter the catalog.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	caps := service.Capabilities{
		Provider: service.ProviderPi, Label: "Pi", Source: service.CapabilitySourceFallback,
		Modes: service.ProviderModes(false), DefaultMode: service.RunModeDefault,
		Models:  service.WithAutoModel(nil, "Pi default model"),
		Warning: "Add and assign a Pi account in Settings.",
	}
	probe := &modelProbe{}
	if login.Machine != nil {
		if err := login.Machine.Converse(ctx, probe, append(rpcArgs(), "--no-session")...); err != nil {
			caps.Warning = "Could not read the Pi model catalog."
			return caps, err
		}
	}
	if login.ModelProvider != "" {
		probe.models = slices.DeleteFunc(probe.models, func(model service.ModelCapability) bool { return !strings.HasPrefix(model.ID, login.ModelProvider+"/") })
	}
	if len(probe.models) == 0 {
		return caps, adapter.ErrNotSignedIn
	}
	caps.Source = service.CapabilitySourceLive
	caps.Warning = ""
	caps.Models = service.WithAutoModel(probe.models, "Pi default model")
	return caps, nil
}

// SessionFiles matches the complete session ID under Pi's workspace bucket.
func (Adapter) SessionFiles(id string) []string { return []string{"sessions/*/*_" + id + ".jsonl"} }
