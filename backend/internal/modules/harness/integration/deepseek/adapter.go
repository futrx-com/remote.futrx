// Package deepseek runs DeepSeek Harness (dsh) in project containers.
package deepseek

import (
	"context"
	"path"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// Adapter runs a single headless task per process. The runner injects
// the selected account's key and persists the project's DSH_HOME.
type Adapter struct{}

// Manifest describes the native CLI independently of the Claude and Codex
// pairings, sharing only the vendor's model catalog and API key contract.
func (Adapter) Manifest() adapter.Manifest {
	v := vendors.DeepSeek()
	return adapter.Manifest{
		ID:     service.ProviderDeepSeek,
		Label:  "DeepSeek Harness",
		Scopes: []adapter.Scope{adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Name:               "DeepSeek Harness",
			ImageLabel:         "deepseek",
			Binary:             "dsh",
			VersionArgs:        []string{"--version"},
			PackageName:        "@deepseek-ai/dsh",
			Version:            provisioning.MustCLIVersion("DEEPSEEK_HARNESS_VERSION"),
			ReportVersion:      true,
			CheckVersion:       true,
			VerifyAfterInstall: true,
			InstallMode:        provisioning.InstallWithNPM,
			InstallTimeout:     5 * time.Minute,
			WaitTimeout:        2 * time.Minute,
		},
		Features: adapter.Features{
			Sessions: adapter.SessionFeatures{Resume: true},
			Platform: adapter.PlatformFeatures{Streaming: adapter.StreamBlocks},
		},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID: "api-key", Label: v.KeyLabel, Kind: adapter.AuthAPIKey,
			Instructions: "Add a DeepSeek API key to run DeepSeek Harness in project chats.",
			Key: adapter.KeyForm{
				CreateURL: v.KeyURL, CreateLabel: v.KeyURLLabel,
				Fields: []adapter.KeyField{{Label: v.KeyLabel, EnvVar: v.KeyVariable, Secret: true}},
				// Override endpoint discovery from the project's .env.
				Env: []string{"DEEPSEEK_BASE_URL=https://api.deepseek.com/anthropic"},
			},
			SavedAccounts: true,
		}}},
		Home: adapter.Home{Dir: ".dsh", EnvVar: "DSH_HOME", ProjectScoped: true},
		PersistentState: []provisioning.PersistentDirectory{{
			Device: "deepseek-home", HostDirectory: "deepseek", ContainerPath: "/root/.dsh",
		}},
		Skills:     adapter.Skills{Invocation: adapter.SkillsNone},
		Compaction: adapter.Compaction{Rules: compaction.DefaultRules()},
	}
}

// ValidateKeyFormat checks local syntax without contacting the provider.
func (Adapter) ValidateKeyFormat(_ string, keys map[string]string) error {
	return vendors.CheckFormat(keys[vendors.DeepSeek().KeyVariable])
}

// ValidateKey uses DeepSeek's model list to check access without spending tokens.
func (a Adapter) ValidateKey(ctx context.Context, method string, keys map[string]string) error {
	if err := a.ValidateKeyFormat(method, keys); err != nil {
		return err
	}
	v := vendors.DeepSeek()
	return v.CheckKey(ctx, nil, keys[v.KeyVariable])
}

// Capabilities exposes only text input, as the headless profile reads stdin.
func (Adapter) Capabilities(_ context.Context, login adapter.Login) (service.Capabilities, error) {
	v := vendors.DeepSeek()
	caps := service.Capabilities{
		Provider: service.ProviderDeepSeek, Label: "DeepSeek Harness", Source: service.CapabilitySourceLive,
		Modes: service.ProviderModes(false), DefaultMode: service.RunModeDefault,
	}
	for i, m := range v.Models {
		m.Images = false
		caps.Models = append(caps.Models, m.Capability(v.Label, i == 0))
	}
	if login.Keys[v.KeyVariable] == "" {
		caps.Source = service.CapabilitySourceFallback
		caps.Warning = "Add a DeepSeek API key in Settings → Harnesses."
		return caps, adapter.ErrNotSignedIn
	}
	return caps, nil
}

// Launch selects a catalog model through a per-turn overlay. No credentials
// or prompt text are written there. Unattended calls requiring consent fail.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if at.Scope != adapter.ScopeProject {
		return adapter.LaunchSpec{}, adapter.ErrInvalidInput
	}
	model := vendors.Pick(vendors.DeepSeek().Models, run.Request.Model)
	patch := "- id: agent-default-model\n  config:\n    provider: deepseek-official\n    model: " + model.ID + "\n"
	args := []string{"--profile", "headless", "--patch", path.Join(at.TempDir, "model.yml"), "--json", "--permission-mode", "workspace-write", "--approval-policy", "never"}
	if id := run.Request.ResumeID; id != "" {
		args = append(args, "--session-id", id)
	}
	return adapter.LaunchSpec{
		Args:      append(args, "-"),
		Env:       []string{"DSH_TELEMETRY_DISABLED=1"},
		TempFiles: []adapter.TempFile{{Name: "model.yml", Content: []byte(patch)}},
	}, nil
}

// NewProtocol tracks the selected model and the native session for one turn.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	model := vendors.Pick(vendors.DeepSeek().Models, run.Request.Model)
	return &protocol{req: run.Request, usage: service.Usage{Model: model.ID}}
}

// ClassifyFailure recognizes a missing saved session before task submission.
func (Adapter) ClassifyFailure(f adapter.Failure) error {
	if id := f.Run.Request.ResumeID; id != "" && !f.Started && strings.Contains(f.Stderr, `session "`+id+`" does not exist`) {
		return service.ErrSessionNotFound
	}
	if strings.Contains(f.Stderr, "MISSING_CREDENTIAL") {
		return adapter.ErrNotSignedIn
	}
	return nil
}
