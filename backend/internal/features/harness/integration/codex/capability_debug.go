package codex

import (
	"encoding/json"
	"errors"
)

// debugCatalog is the JSON that `codex debug models` prints.
type debugCatalog struct {
	Models []debugModelItem `json:"models"`
}

// debugModelItem is one model in the `codex debug models` catalog.
type debugModelItem struct {
	ContextWindow         int                  `json:"context_window"`
	EffectiveWindowPct    int                  `json:"effective_context_window_percent"`
	Slug                  string               `json:"slug"`
	DisplayName           string               `json:"display_name"`
	Description           string               `json:"description"`
	DefaultReasoningLevel string               `json:"default_reasoning_level"`
	Visibility            string               `json:"visibility"`
	SupportedReasoning    []debugReasoningItem `json:"supported_reasoning_levels"`
	ServiceTiers          []serviceTierItem    `json:"service_tiers"`
}

// debugReasoningItem is a reasoning level a debug-catalog model supports.
type debugReasoningItem struct {
	Effort      string `json:"effort"`
	Description string `json:"description"`
}

// parseDebugModels reads the models `codex debug models` lists as model/list
// items: the visible ones, in order, the first as the default.
func parseDebugModels(output []byte) (modelListResponse, error) {
	var debug debugCatalog
	if err := json.Unmarshal(output, &debug); err != nil {
		return modelListResponse{}, err
	}
	var result modelListResponse
	for _, model := range debug.Models {
		if model.Visibility != "" && model.Visibility != "list" {
			continue
		}
		item := modelListItem{
			ContextWindow: model.ContextWindow, EffectiveWindowPct: model.EffectiveWindowPct,
			ID: model.Slug, Model: model.Slug, DisplayName: model.DisplayName,
			Description: model.Description, DefaultReasoningEffort: model.DefaultReasoningLevel,
			IsDefault: len(result.Data) == 0,
		}
		for _, effort := range model.SupportedReasoning {
			item.SupportedReasoningEfforts = append(
				item.SupportedReasoningEfforts,
				reasoningEffortItem{ReasoningEffort: effort.Effort, Description: effort.Description},
			)
		}
		for _, tier := range model.ServiceTiers {
			item.ServiceTiers = append(item.ServiceTiers, serviceTierItem{
				ID: tier.ID, Name: tier.Name, Description: tier.Description,
			})
		}
		result.Data = append(result.Data, item)
	}
	if len(result.Data) == 0 {
		return modelListResponse{}, errors.New("codex debug catalog returned no visible models")
	}
	return result, nil
}
