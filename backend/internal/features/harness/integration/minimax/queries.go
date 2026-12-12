package minimax

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// capabilities lists the MiniMax models key may use, each with the window
// the app server gives it and its efforts, after Auto; without a key, or
// when MiniMax cannot list them, the fallback catalog with a warning.
func capabilities(ctx context.Context, endpoints APIEndpoints, key string) (service.Capabilities, error) {
	if key == "" {
		caps := fallbackCapabilities()
		caps.Warning = "Add a MiniMax Token Plan subscription key to discover models"
		return caps, ErrMiniMaxAPIKeyMissing
	}
	discovered, err := catalog(endpoints).Models(ctx, key)
	if err != nil {
		caps := fallbackCapabilities()
		caps.Warning = "MiniMax models could not be read from the provider"
		return caps, fmt.Errorf("minimax capability discovery: %w", err)
	}
	models := make([]service.ModelCapability, 0, len(discovered))
	for index, item := range discovered {
		window := item.ContextWindow
		if window <= 0 {
			window = item.ContextLength
		}
		// The app server can impose a smaller window than the upstream model.
		window = min(window, miniMaxModelContextWindow(item.ID))
		reasoning, defaultReasoning := miniMaxReasoningCapabilities(item.ID)
		models = append(models, service.ModelCapability{
			ID: item.ID, Label: item.ID, Description: MiniMaxLabel, ContextWindowTokens: window,
			ProviderDefault: index == 0, ReasoningEfforts: reasoning, DefaultReasoningEffort: string(defaultReasoning),
		})
	}
	return service.Capabilities{
		Provider: service.ProviderMiniMax, Label: MiniMaxLabel, Source: service.CapabilitySourceLive,
		Models: service.WithAutoModel(models, MiniMaxAutoModelLabel), Modes: service.ProviderModes(true), DefaultMode: service.RunModeDefault,
	}, nil
}

// resolve returns the model requested resolves to among those key may use,
// the first when requested names none, and the catalog of those models the
// app server reads.
func resolve(ctx context.Context, endpoints APIEndpoints, key, requested string) (string, []byte, error) {
	if key == "" {
		return "", nil, ErrMiniMaxAPIKeyMissing
	}
	discovered, err := catalog(endpoints).Models(ctx, key)
	if err != nil {
		return "", nil, err
	}
	models := make([]string, len(discovered))
	for i, model := range discovered {
		models[i] = model.ID
	}
	model, err := resolveMiniMaxModel(models, requested)
	if err != nil {
		return "", nil, err
	}
	catalog, err := buildRuntimeModelCatalog(models)
	return model, catalog, err
}

// readQuota reads the coding Token Plan's limits of key.
func readQuota(ctx context.Context, endpoints APIEndpoints, key string) ([]service.Quota, error) {
	if key == "" {
		return nil, ErrMiniMaxAPIKeyMissing
	}
	rows, err := validator(endpoints).tokenPlan(ctx, key)
	if err != nil {
		return nil, err
	}
	return miniMaxPlanWindows(rows, time.Now())
}

// TokenPlanQuota reads the coding Token Plan's limits of key from
// MiniMax, for other harnesses that use MiniMax's models. A key that is
// not a Token Plan key has none.
func TokenPlanQuota(ctx context.Context, key string) ([]service.Quota, error) {
	if !strings.HasPrefix(key, MiniMaxTokenPlanKeyPrefix) {
		return nil, nil
	}
	return readQuota(ctx, APIEndpoints{}, key)
}

// validator returns the Token Plan client of endpoints.
func validator(endpoints APIEndpoints) *apiKeyValidator {
	return newAPIKeyValidator(resolvedEndpoints(endpoints))
}

// catalog returns the model list client of endpoints.
func catalog(endpoints APIEndpoints) *modelCatalogClient {
	return newModelCatalogClient(resolvedEndpoints(endpoints))
}

// resolvedEndpoints returns endpoints, with MiniMax's own for those it
// leaves unset.
func resolvedEndpoints(endpoints APIEndpoints) APIEndpoints {
	if endpoints.TokenPlanURL == "" {
		endpoints.TokenPlanURL = MiniMaxTokenPlanValidationURL
	}
	if endpoints.ModelsURL == "" {
		endpoints.ModelsURL = MiniMaxModelsURL
	}
	return endpoints
}
