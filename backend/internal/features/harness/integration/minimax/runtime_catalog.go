package minimax

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// buildRuntimeModelCatalog returns the JSON runtime model catalog for
// modelIDs, in order, with the reasoning levels each supports. It fails when
// an ID is not a normalized MiniMax-M model ID or the list is empty.
func buildRuntimeModelCatalog(modelIDs []string) ([]byte, error) {
	models := make([]codexharness.CatalogModel, 0, len(modelIDs))
	for _, id := range modelIDs {
		if service.NormalizeModelID(id) != id || !isMiniMaxLanguageModel(id) {
			return nil, fmt.Errorf("%w: %q", ErrMiniMaxModelDiscoveryUnavailable, id)
		}
		levels := []codexharness.CatalogReasoningLevel{{
			Effort:      MiniMaxReasoningAdaptive,
			Description: MiniMaxReasoningAdaptiveDescription,
		}}
		if miniMaxSupportsThinkingToggle(id) {
			levels = append([]codexharness.CatalogReasoningLevel{{
				Effort:      MiniMaxReasoningDisabled,
				Description: MiniMaxReasoningDisabledDescription,
			}}, levels...)
		}
		models = append(models, codexharness.CatalogModel{
			ID:                 id,
			Description:        MiniMaxLabel,
			ReasoningLevels:    levels,
			DefaultReasoning:   MiniMaxReasoningAdaptive,
			ReasoningSummaries: true,
			BaseInstructions:   "You are MiniMax, a coding agent based on " + id + ".",
			Images:             true,
		})
	}
	if len(models) == 0 {
		return nil, ErrMiniMaxModelDiscoveryUnavailable
	}
	return codexharness.ModelCatalog(models)
}

// miniMaxRuntimeCatalogAsset returns the runtime asset that publishes content
// as the model catalog in MiniMax's container home.
func miniMaxRuntimeCatalogAsset(content []byte) provisioning.RuntimeAsset {
	return codexharness.CatalogAsset(content, MiniMaxContainerHome)
}
