package kimi

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// rawObject is a JSON object with its values left undecoded, so fields of
// Kimi's provider catalog can be read under any of several key spellings.
type rawObject map[string]json.RawMessage

// parseProviderCatalog builds Kimi's live capability catalog from the JSON of
// `kimi provider list --json` (raw) and the plain `kimi provider list` text
// (defaults), whose "Default model:" line marks the provider default. Only
// Default mode is offered. It fails if the JSON cannot be decoded.
func parseProviderCatalog(raw []byte, defaults string) (service.Capabilities, error) {
	models, err := parseProviderModels(raw, parseDefaultModel(defaults))
	if err != nil {
		return service.Capabilities{}, err
	}
	return service.Capabilities{
		Provider:    service.ProviderKimi,
		Label:       "Kimi",
		Source:      service.CapabilitySourceLive,
		Models:      service.WithAutoModel(models, autoModelLabel),
		Modes:       service.ProviderModes(false), // Kimi rejects --plan in print mode.
		DefaultMode: service.RunModeDefault,
	}, nil
}

// parseProviderModels decodes the "models" field of Kimi's provider catalog,
// which is either an object keyed by alias or an array of model objects named
// by "alias", "id", or "model". It returns the models sorted by alias, skipping
// unsafe or repeated aliases, and marks configuredDefault (or else the
// catalog's default_model) as the provider default. Empty input or a missing
// models field yields nil; malformed JSON is an error.
func parseProviderModels(raw []byte, configuredDefault string) ([]service.ModelCapability, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, nil
	}
	var root rawObject
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("decode kimi provider catalog: %w", err)
	}
	modelsRaw := root["models"]
	if len(modelsRaw) == 0 || string(modelsRaw) == "null" {
		return nil, nil
	}
	globalDefault := rawString(root, "default_model", "defaultModel")
	if configuredDefault != "" {
		globalDefault = configuredDefault
	}

	var byAlias map[string]json.RawMessage
	if err := json.Unmarshal(modelsRaw, &byAlias); err == nil {
		modelsByAlias := make(map[string]json.RawMessage, len(byAlias))
		for alias, model := range byAlias {
			if safe := normalizeKimiModel(alias); safe != "" {
				modelsByAlias[safe] = model
			}
		}
		aliases := make([]string, 0, len(modelsByAlias))
		for alias := range modelsByAlias {
			aliases = append(aliases, alias)
		}
		sort.Strings(aliases)
		models := make([]service.ModelCapability, 0, len(aliases))
		for _, alias := range aliases {
			models = append(models, parseModel(alias, modelsByAlias[alias], globalDefault))
		}
		return models, nil
	}

	var items []json.RawMessage
	if err := json.Unmarshal(modelsRaw, &items); err != nil {
		return nil, fmt.Errorf("decode kimi models: %w", err)
	}
	models := make([]service.ModelCapability, 0, len(items))
	seen := make(map[string]bool)
	for _, item := range items {
		var object rawObject
		if json.Unmarshal(item, &object) != nil {
			continue
		}
		alias := normalizeKimiModel(rawString(object, "alias", "id", "model"))
		if alias == "" || seen[alias] {
			continue
		}
		seen[alias] = true
		models = append(models, parseModel(alias, item, globalDefault))
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	return models, nil
}

// parseModel builds the capability for one catalog model, letting values in its
// "overrides" object win over its own fields. The label is the display name,
// else the provider model, else alias; the description names the underlying
// provider model when it differs from the label. Reasoning efforts come from
// support_efforts with Auto first, and the default effort is kept only if it is
// one of them. The model is the provider default when alias is globalDefault.
func parseModel(
	alias string,
	raw json.RawMessage,
	globalDefault string,
) service.ModelCapability {
	var object rawObject
	_ = json.Unmarshal(raw, &object)
	var overrides rawObject
	if overrideRaw := object["overrides"]; len(overrideRaw) > 0 {
		_ = json.Unmarshal(overrideRaw, &overrides)
	}
	value := func(keys ...string) string {
		if result := rawString(overrides, keys...); result != "" {
			return result
		}
		return rawString(object, keys...)
	}
	values := func(keys ...string) []string {
		if result, exists := rawStringList(overrides, keys...); exists {
			return result
		}
		result, _ := rawStringList(object, keys...)
		return result
	}

	providerModel := strings.TrimSpace(value("model"))
	displayName := value("display_name", "displayName")
	if displayName == "" {
		displayName = providerModel
	}
	if displayName == "" {
		displayName = alias
	}
	description := value("description")
	if providerModel != "" && !strings.EqualFold(providerModel, displayName) {
		modelDescription := "Provider model: " + providerModel
		if description == "" {
			description = modelDescription
		} else {
			description += " · " + modelDescription
		}
	}

	reasoning := []service.CapabilityOption{}
	for _, effort := range values("support_efforts", "supportEfforts") {
		effort = service.NormalizeCapabilityValue(effort)
		if effort == "" {
			continue
		}
		if len(reasoning) == 0 {
			reasoning = append(reasoning, service.AutoOption())
		}
		reasoning = append(reasoning, service.CapabilityOption{
			Value: effort,
			Label: capabilityLabel(effort),
		})
	}
	defaultEffort := service.NormalizeCapabilityValue(value("default_effort", "defaultEffort"))
	if !hasCapabilityOption(reasoning, defaultEffort) {
		defaultEffort = ""
	}
	return service.ModelCapability{
		ContextWindowTokens:    kimiContextWindow(overrides, object),
		ID:                     alias,
		Label:                  displayName,
		Description:            description,
		ProviderDefault:        alias == globalDefault,
		ReasoningEfforts:       reasoning,
		DefaultReasoningEffort: defaultEffort,
	}
}

// hasCapabilityOption reports whether options contains one with the given
// value. An empty value never matches.
func hasCapabilityOption(options []service.CapabilityOption, value string) bool {
	if value == "" {
		return false
	}
	for _, option := range options {
		if option.Value == value {
			return true
		}
	}
	return false
}

// rawString returns the trimmed value of the first of keys in object that holds
// a non-empty JSON string, or "" if none does. Non-string values are skipped.
func rawString(object rawObject, keys ...string) string {
	for _, key := range keys {
		raw := object[key]
		if len(raw) == 0 {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) == nil {
			if value = strings.TrimSpace(value); value != "" {
				return value
			}
		}
	}
	return ""
}

// parseDefaultModel returns the model named on the first "Default model:" line
// of `kimi provider list` text output, or "" if there is none or it is unsafe.
func parseDefaultModel(output string) string {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Default model:") {
			continue
		}
		return normalizeKimiModel(strings.TrimSpace(strings.TrimPrefix(line, "Default model:")))
	}
	return ""
}

// rawStringList returns the string array under the first of keys in object that
// holds one, and whether one was found, so an explicitly empty list can be told
// apart from a missing key.
func rawStringList(object rawObject, keys ...string) ([]string, bool) {
	for _, key := range keys {
		raw := object[key]
		if len(raw) == 0 {
			continue
		}
		var values []string
		if json.Unmarshal(raw, &values) == nil {
			return values, true
		}
	}
	return nil, false
}

// normalizeKimiModel returns value trimmed of surrounding space, or "" when it
// is empty, longer than 256 bytes, or contains control characters, so the
// result is safe to use as a model ID and a --model argument.
func normalizeKimiModel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > maxModelBytes {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return value
}

// capabilityLabel turns an effort value into a display label by capitalizing
// each word separated by "-" or "_" and joining them with spaces; "xhigh"
// becomes "XHigh".
func capabilityLabel(value string) string {
	if strings.EqualFold(value, "xhigh") {
		return "XHigh"
	}
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == '-' || r == '_' })
	for index, part := range parts {
		if part != "" {
			parts[index] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	if len(parts) == 0 {
		return value
	}
	return strings.Join(parts, " ")
}

// kimiContextWindow returns the first positive context-window size found in
// sources, checked in order under several key spellings, or 0 if none has one.
func kimiContextWindow(sources ...rawObject) int {
	for _, obj := range sources {
		for _, key := range []string{"max_context_size", "maxContextSize", "max_context_tokens", "context_length", "context_window", "contextWindow"} {
			var n int
			if json.Unmarshal(obj[key], &n) == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}
