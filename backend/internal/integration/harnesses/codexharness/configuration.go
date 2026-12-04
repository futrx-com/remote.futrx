// Package codexharness owns the shared Codex CLI and app-server mechanics used
// by provider adapters that supply their own identity, configuration, and
// execution environment.
package codexharness

import (
	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

// NewCLISpec returns the shared Codex CLI installation policy used by
// providers backed by the Codex app-server protocol.
func NewCLISpec(name, imageLabel string) provisioning.CLISpec {
	return provisioning.CLISpec{
		Name:               name,
		ImageLabel:         imageLabel,
		Binary:             configconstants.CodexHarnessBinary,
		VersionArgs:        []string{configconstants.CodexHarnessVersionFlag},
		PackageName:        configconstants.CodexHarnessPackage,
		Version:            provisioning.MustCLIVersion(configconstants.CodexHarnessVersionPin),
		CheckVersion:       true,
		VerifyAfterInstall: true,
		ReportVersion:      true,
		InstallMode:        provisioning.InstallWithNPM,
		InstallTimeout:     configconstants.CodexHarnessInstallTimeout,
		WaitTimeout:        configconstants.CodexHarnessWaitTimeout,
	}
}

// AppServerArgs builds the shared app-server and optional Browser MCP
// arguments around provider-specific Codex configuration arguments.
func AppServerArgs(providerConfig []string, req harness.RunRequest) []string {
	args := make([]string, 1, 1+len(providerConfig)+4)
	args[0] = configconstants.CodexHarnessAppServer
	args = append(args, providerConfig...)
	// Set process-wide policy at launch, before app-server initializes its tools.
	if req.ContextOperation == harness.CompactContext {
		provider := compactModelProvider(req.Provider)
		if provider == localOpenAIProvider {
			args = append(args,
				"-c", `model_providers.openai_local_compact.name="OpenAI"`,
				"-c", `model_providers.openai_local_compact.wire_api="responses"`,
				"-c", "model_providers.openai_local_compact.requires_openai_auth=true",
			)
		}
		args = append(args, "-c", "model_providers."+provider+`.capabilities.remote_compaction="unsupported"`, "-c", "features.token_budget=false")
		return append(args,
			"-c", "mcp_servers={}",
			"-c", "features.shell_tool=false",
			"-c", "features.unified_exec=false",
			"-c", "features.apps=false",
			"-c", "features.hooks=false",
			"-c", "features.multi_agent=false",
			"-c", `web_search="disabled"`,
		)
	}
	// Repeated fit probes must not run project compaction hooks. Keep the
	// receiver's normal model, tool declarations and native compact provider.
	if req.ContextOperation == harness.CompactIncomingContext {
		args = append(args, "-c", "features.hooks=false")
	}
	if req.EnableBrowser {
		args = append(args,
			"-c", configconstants.CodexHarnessBrowserCommand,
			"-c", configconstants.CodexHarnessBrowserArgs,
		)
	}
	return args
}
