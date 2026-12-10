package claude

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory returns Claude's complete module definition. The profile and
// descriptor are immutable policy; runtime and auth state are created afresh
// each time the catalog builds an application runtime.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	profile := Profile()
	profile.Credentials.HostDir = claudeHomeDir(host)
	profile.Credentials.Files[0].HostPath = claudeGlobalConfigPath(host)
	profile.Credentials.Files[1].HostPath = claudeCredentialPath(host)
	return module.NewFactory(module.Descriptor{
		ID:                  service.ProviderClaude,
		Label:               "Claude",
		ExecutionScopes:     []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:                module.AuthManagedCode,
		AuthInstructions:    "Starts `claude auth login --claudeai` on the host. Sign in with your Anthropic subscription; credentials are shared with project containers.",
		SatisfiesAccessGate: true,
		LegacySkillRoots: []string{
			"/root/.claude/skills",
		},
		Features: module.Features{
			Sessions:              module.SessionSupport{Resume: true, Fork: true},
			Skills:                module.SkillsSlashCommand,
			ApplicationTools:      true,
			StreamingPresentation: module.StreamingBlocks,
		},
	}, &profile, func(deps module.Dependencies, validatedProfile *provisioning.Profile) (module.Components, error) {
		cliAuth, err := NewAuth(deps.Accounts, deps.Launcher, host)
		if err != nil {
			return module.Components{}, err
		}
		binding := auth.NewCodeBinding(service.ProviderClaude, cliAuth.code)
		// A nil *AccountService in the interface would read as available.
		if cliAuth.accounts != nil {
			binding = binding.WithAccounts(cliAuth.accounts)
		}
		return module.Components{
			Provider: newProvider(
				deps.ProjectPreparer,
				deps.CredentialCollector,
				*validatedProfile,
				deps.CredentialSyncTimeout,
				cliAuth.accounts,
				deps.AccountAuthorizer,
				host,
			),
			Auth: &binding,
		}, nil
	}, module.WithProjectPreparation(module.ProjectPreparationPolicy{}))
}

var (
	_ service.Provider      = (*Provider)(nil)
	_ module.FactoryBuilder = NewFactory
)
