package kimi

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory returns Kimi's complete module definition, including its runtime,
// authentication flow, feature declarations, and provisioning profile. The
// profile's host credential folder follows host, as Kimi's login and
// authentication check do.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	profile := Profile()
	profile.Credentials.Directory.HostPath = kimiCredsDir(host)
	return module.NewFactory(module.Descriptor{
		ID:                  service.ProviderKimi,
		Label:               "Kimi",
		ExecutionScopes:     []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:                module.AuthManagedDevice,
		AuthInstructions:    "Starts `kimi login` on the host. Sign in with your Kimi Code subscription using the displayed device code.",
		SatisfiesAccessGate: true,
		Features: module.Features{
			Sessions:              module.SessionSupport{Resume: true, BindsInstructions: true},
			Skills:                module.SkillsInstructions,
			ApplicationTools:      true,
			StreamingPresentation: module.StreamingBlocks,
		},
	}, &profile, func(deps module.Dependencies, validatedProfile *provisioning.Profile) (module.Components, error) {
		binding := auth.NewDeviceBinding(service.ProviderKimi, NewAuth(deps.Launcher, host))
		return module.Components{
			Provider: newProvider(
				deps.ProjectPreparer,
				deps.CredentialCollector,
				*validatedProfile,
				deps.CredentialSyncTimeout,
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
