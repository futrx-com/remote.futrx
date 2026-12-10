package antigravity

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory returns Antigravity's complete module definition. Authentication is
// provider-owned and external, while the shared profile supplies deterministic
// host and project provisioning policy.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	profile := Profile()
	return module.NewFactory(module.Descriptor{
		ID:               service.ProviderAntigravity,
		Label:            "Antigravity",
		ExecutionScopes:  []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:             module.AuthExternal,
		AuthInstructions: "Open the project's Terminal application, run `agy`, and complete its sign-in flow.",
		Features: module.Features{
			Sessions:              module.SessionSupport{Resume: true},
			Skills:                module.SkillsInstructions,
			ApplicationTools:      true,
			StreamingPresentation: module.StreamingBlocks,
		},
	}, &profile, func(deps module.Dependencies, validatedProfile *provisioning.Profile) (module.Components, error) {
		binding := auth.NewExternalBinding(service.ProviderAntigravity)
		return module.Components{
			Provider: newProvider(
				deps.ProjectPreparer,
				validatedProfile.CLI.Binary,
				deps.AccountAuthorizer,
				host,
			),
			Auth: &binding,
		}, nil
	})
}

var (
	_ service.Provider      = (*Provider)(nil)
	_ module.FactoryBuilder = NewFactory
)
