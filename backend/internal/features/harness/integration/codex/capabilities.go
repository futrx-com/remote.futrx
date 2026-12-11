package codex

import (
	"encoding/json"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// modelListResponse is the Codex app server's model/list result: a page of
// models and the cursor for the next page. It also carries all pages merged,
// or the models read from `codex debug models`.
type modelListResponse struct {
	Data       []modelListItem `json:"data"`
	NextCursor string          `json:"nextCursor"`
}

// modelListItem is one model in a model/list result, with its original JSON in
// Raw.
type modelListItem struct {
	ContextWindow             int                   `json:"contextWindow"`
	EffectiveWindowPct        int                   `json:"effectiveContextWindowPercent"`
	ID                        string                `json:"id"`
	Model                     string                `json:"model"`
	DisplayName               string                `json:"displayName"`
	Description               string                `json:"description"`
	DefaultReasoningEffort    string                `json:"defaultReasoningEffort"`
	DefaultServiceTier        string                `json:"defaultServiceTier"`
	IsDefault                 bool                  `json:"isDefault"`
	SupportedReasoningEfforts []reasoningEffortItem `json:"supportedReasoningEfforts"`
	ServiceTiers              []serviceTierItem     `json:"serviceTiers"`
	InputModalities           []string              `json:"inputModalities"`
	SupportsPersonality       bool                  `json:"supportsPersonality"`
	MultiAgentVersion         string                `json:"multiAgentVersion"`
	Hidden                    bool                  `json:"hidden"`
	ModelSpecialty            string                `json:"modelSpecialty"`
	Upgrade                   string                `json:"upgrade"`
	UpgradeInfo               json.RawMessage       `json:"upgradeInfo"`
	AvailabilityNux           json.RawMessage       `json:"availabilityNux"`
	Raw                       json.RawMessage       `json:"-"`
}

// reasoningEffortItem is a reasoning effort a model supports, with its
// description.
type reasoningEffortItem struct {
	ReasoningEffort string `json:"reasoningEffort"`
	Description     string `json:"description"`
}

// serviceTierItem is a service tier a model offers: its ID, display name, and
// description.
type serviceTierItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// collaborationModeListResponse is the Codex app server's
// collaborationMode/list result.
type collaborationModeListResponse struct {
	Data []collaborationModeItem `json:"data"`
}

// collaborationModeItem is one collaboration mode in a collaborationMode/list
// result: its name, mode value, model, and reasoning effort, with its original
// JSON in Raw.
type collaborationModeItem struct {
	Name            string          `json:"name"`
	Mode            string          `json:"mode"`
	Model           string          `json:"model"`
	ReasoningEffort string          `json:"reasoning_effort"`
	Raw             json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the item and keeps a copy of its original JSON in Raw.
func (item *modelListItem) UnmarshalJSON(data []byte) error {
	type alias modelListItem
	var decoded alias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*item = modelListItem(decoded)
	item.Raw = cloneRaw(data)
	return nil
}

// UnmarshalJSON decodes the item and keeps a copy of its original JSON in Raw.
func (item *collaborationModeItem) UnmarshalJSON(data []byte) error {
	type alias collaborationModeItem
	var decoded alias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*item = collaborationModeItem(decoded)
	item.Raw = cloneRaw(data)
	return nil
}

// buildCapabilities converts Codex's model and collaboration-mode lists into
// live capabilities. Each model's context window is scaled by its effective
// percentage, an Auto option leads its reasoning efforts and service tiers, and
// models without an ID are skipped.
func buildCapabilities(models modelListResponse, providerModes collaborationModeListResponse) service.Capabilities {
	items := make([]service.ModelCapability, 0, len(models.Data))
	for _, raw := range models.Data {
		id := strings.TrimSpace(raw.Model)
		if id == "" {
			id = strings.TrimSpace(raw.ID)
		}
		if id == "" {
			continue
		}
		window := raw.ContextWindow
		if pct := raw.EffectiveWindowPct; pct > 0 && pct <= 100 {
			window = window * pct / 100
		}
		model := service.ModelCapability{
			ID:              id,
			Label:           firstNonEmpty(raw.DisplayName, id),
			Description:     raw.Description,
			ProviderDefault: raw.IsDefault, ContextWindowTokens: window,
			DefaultReasoningEffort: raw.DefaultReasoningEffort,
			DefaultServiceTier:     raw.DefaultServiceTier,
			InputModalities:        append([]string(nil), raw.InputModalities...),
			SupportsPersonality:    raw.SupportsPersonality,
			MultiAgentVersion:      raw.MultiAgentVersion,
			Hidden:                 raw.Hidden,
			ModelSpecialty:         raw.ModelSpecialty,
			Upgrade:                raw.Upgrade,
			UpgradeInfo:            cloneRaw(raw.UpgradeInfo),
			AvailabilityNux:        cloneRaw(raw.AvailabilityNux),
			Raw:                    cloneRaw(raw.Raw),
		}
		if len(raw.SupportedReasoningEfforts) > 0 {
			model.ReasoningEfforts = append(model.ReasoningEfforts, service.AutoOption())
		}
		for _, effort := range raw.SupportedReasoningEfforts {
			model.ReasoningEfforts = append(model.ReasoningEfforts, service.CapabilityOption{
				Value: effort.ReasoningEffort, Label: effortLabel(effort.ReasoningEffort), Description: effort.Description,
			})
		}
		if len(raw.ServiceTiers) > 0 {
			model.ServiceTiers = append(model.ServiceTiers, service.AutoOption())
		}
		for _, tier := range raw.ServiceTiers {
			model.ServiceTiers = append(model.ServiceTiers, service.CapabilityOption{
				Value: tier.ID, Label: firstNonEmpty(tier.Name, tier.ID), Description: tier.Description,
			})
		}
		items = append(items, model)
	}
	modes := collaborationModeOptions(providerModes)
	return service.Capabilities{
		Provider:    service.ProviderCodex,
		Label:       "Codex",
		Source:      service.CapabilitySourceLive,
		Models:      service.WithAutoModel(items, "Codex default"),
		Modes:       modes,
		DefaultMode: service.RunModeDefault,
	}
}

// collaborationModeOptions returns one run-mode option per distinct normalized
// mode in providerModes, or only the Default mode when Codex reported none.
func collaborationModeOptions(providerModes collaborationModeListResponse) []service.CapabilityOption {
	options := make([]service.CapabilityOption, 0, len(providerModes.Data))
	seen := make(map[string]struct{}, len(providerModes.Data))
	for _, mode := range providerModes.Data {
		value := service.NormalizeCapabilityValue(mode.Mode)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		options = append(options, service.CapabilityOption{
			Value:           value,
			Label:           firstNonEmpty(mode.Name, effortLabel(value)),
			Model:           mode.Model,
			ReasoningEffort: mode.ReasoningEffort,
			Raw:             cloneRaw(mode.Raw),
		})
	}
	if len(options) == 0 {
		return service.ProviderModes(false)
	}
	return options
}

// fallbackCapabilities returns the capabilities offered when the CLI cannot be
// queried: only the Codex default model and the Default run mode.
func fallbackCapabilities() service.Capabilities {
	return service.Capabilities{
		Provider:    service.ProviderCodex,
		Label:       "Codex",
		Source:      service.CapabilitySourceFallback,
		Models:      service.WithAutoModel(nil, "Codex default"),
		Modes:       service.ProviderModes(false),
		DefaultMode: service.RunModeDefault,
	}
}

// effortLabel returns the display label for a reasoning effort or mode value:
// "XHigh" for xhigh, "Auto" for empty, otherwise the value capitalized.
func effortLabel(value string) string {
	if strings.EqualFold(value, "xhigh") {
		return "XHigh"
	}
	if value == "" {
		return "Auto"
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

// firstNonEmpty returns the first of values that is not blank, unchanged, or ""
// when all are blank.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// cloneRaw returns a copy of raw that does not share its backing array, or nil
// when raw is empty.
func cloneRaw(raw json.RawMessage) json.RawMessage {
	return append(json.RawMessage(nil), raw...)
}
