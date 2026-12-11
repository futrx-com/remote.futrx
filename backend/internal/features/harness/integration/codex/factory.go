package codex

import (
	"path/filepath"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory returns Codex's complete module definition. Runtime and auth state
// are constructed together for each application runtime so the normalized
// warning observes the same auth instance as the binding.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	profile := Profile()
	credentialPath := newHostPaths(host).credentialPath()
	profile.Credentials.HostDir = filepath.Dir(credentialPath)
	profile.Credentials.Files[0].HostPath = credentialPath
	return module.NewFactory(module.Descriptor{
		ID:                  service.ProviderCodex,
		Label:               "Codex",
		Default:             true,
		ExecutionScopes:     []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:                module.AuthManagedDevice,
		AuthInstructions:    "Starts `codex login --device-auth` on the host. Sign in with ChatGPT so Codex uses subscription limits instead of API-key billing.",
		SatisfiesAccessGate: true,
		LegacySkillRoots: []string{
			"/root/.codex/skills",
		},
		Features: module.Features{
			Sessions:              module.SessionSupport{Resume: true, Fork: true},
			Skills:                module.SkillsDollarMention,
			ApplicationTools:      true,
			ExecutionPolicies:     true,
			StreamingPresentation: module.StreamingBlocks,
		},
	}, &profile, func(deps module.Dependencies, validatedProfile *provisioning.Profile) (module.Components, error) {
		cliAuth, err := NewAuth(deps.Accounts, deps.Launcher, host)
		if err != nil {
			return module.Components{}, err
		}
		binding := auth.NewDeviceBinding(service.ProviderCodex, cliAuth.device).WithWarning(func() string {
			if cliAuth.Status().UsesAPIKey {
				return "Codex is logged in with an API key. Sign in with ChatGPT to use subscription limits."
			}
			return ""
		})
		// Attach only a real service: a nil pointer inside the interface
		// would still report saved accounts as available.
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
				cliAuth.paths,
			),
			Auth: &binding,
		}, nil
	}, module.WithProjectPreparation(module.ProjectPreparationPolicy{
		CLIErrorOperation:  "codex CLI unavailable in container",
		BeforeCredentials:  validateSubscriptionCredentials,
		SkillLinksRequired: true,
	}))
}

var (
	_ service.Provider      = (*Provider)(nil)
	_ module.FactoryBuilder = NewFactory
)
