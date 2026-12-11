package minimax

import (
	"context"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// APIEndpoints are where a MiniMax module sends its API requests: the Token
// Plan endpoint that validates keys and reads plan usage, and the model list.
// NewFactory uses MiniMax's own endpoints; NewFactoryWithEndpoints lets a
// caller, such as a test, point the module at another server.
type APIEndpoints struct {
	// Client sends the requests. Nil uses a client that times out after
	// MiniMaxAPIValidationTimeout and does not follow redirects.
	Client *http.Client
	// TokenPlanURL is the Token Plan remains endpoint.
	TokenPlanURL string
	// ModelsURL is the model list endpoint.
	ModelsURL string
}

// NewFactory returns MiniMax's project-scoped module. The provider uses the
// Codex app-server harness with a separate home and MiniMax Responses endpoint.
func NewFactory(host service.HostEnvironment) (module.Factory, error) {
	return NewFactoryWithEndpoints(APIEndpoints{
		TokenPlanURL: MiniMaxTokenPlanValidationURL,
		ModelsURL:    MiniMaxModelsURL,
	})(host)
}

// NewFactoryWithEndpoints returns the builder of MiniMax's module, as
// NewFactory builds it, with its API requests sent to endpoints.
func NewFactoryWithEndpoints(endpoints APIEndpoints) module.FactoryBuilder {
	return func(service.HostEnvironment) (module.Factory, error) {
		return newFactory(endpoints)
	}
}

// newFactory returns MiniMax's module, whose key validation, plan usage, and
// model discovery call endpoints.
func newFactory(endpoints APIEndpoints) (module.Factory, error) {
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
		tokenPlans := newAPIKeyValidator(endpoints)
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
				newModelCatalogClient(endpoints),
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
