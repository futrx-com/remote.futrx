package minimax

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory returns MiniMax's project-scoped module. The provider uses the
// Codex app-server harness with a separate home and MiniMax Responses endpoint.
func NewFactory(service.HostEnvironment) (module.Factory, error) {
	profile := Profile()
	return module.NewFactory(module.Descriptor{
		ID:               service.ProviderMiniMax,
		Label:            MiniMaxLabel,
		ExecutionScopes:  []module.ExecutionScope{module.ScopeProject},
		Auth:             module.AuthManagedAPIKey,
		AuthInstructions: MiniMaxAuthInstructions,
		APIKeyAuth: &module.APIKeyAuth{
			CreateURL:       MiniMaxAPIKeyCreateURL,
			CreateLabel:     MiniMaxAPIKeyCreateLabel,
			CredentialLabel: MiniMaxAPIKeyCredentialLabel,
		},
		Features: module.Features{
			Sessions:              module.SessionSupport{Resume: true, Fork: true},
			Skills:                module.SkillsDollarMention,
			ApplicationTools:      true,
			ExecutionPolicies:     true,
			StreamingPresentation: module.StreamingBlocks,
		},
	}, &profile, func(deps module.Dependencies, validatedProfile *provisioning.Profile) (module.Components, error) {
		tokenPlans := newAPIKeyValidator()
		apiKeys, err := auth.NewAPIKeyService(
			context.Background(),
			service.ProviderMiniMax,
			deps.APIKeys,
			tokenPlans,
			deps.AccountAuthorizer,
		)
		if err != nil {
			return module.Components{}, err
		}
		if err := apiKeys.EnableAccounts(context.Background(), deps.Accounts, MiniMaxLabel); err != nil {
			return module.Components{}, err
		}
		binding := auth.NewAPIKeyBinding(service.ProviderMiniMax, apiKeys)
		return module.Components{
			Provider: newProvider(
				deps.ProjectPreparer,
				apiKeys,
				newModelCatalogClient(),
				deps.RuntimeAssets,
				validatedProfile.CLI.Binary,
				tokenPlans,
			),
			Auth: &binding,
		}, nil
	}, module.WithProjectPreparation(module.ProjectPreparationPolicy{
		SkillLinksRequired: true,
	}))
}

var (
	_ service.Provider      = (*Provider)(nil)
	_ module.FactoryBuilder = NewFactory
)
