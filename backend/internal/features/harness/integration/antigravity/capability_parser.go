package antigravity

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

var (
	cliEffortChoicesPattern = regexp.MustCompile(`(?im)--effort\s+.*?\(([^)]*)\)`)
	cliModeChoicesPattern   = regexp.MustCompile(`(?im)--mode\s+.*?\(([^)]*)\)`)
)

// parseCLIOutputCatalog builds Antigravity's live catalog from `agy models`
// output and `agy --help` text. Every model gets the --effort choices listed in
// the help, with Auto first, and Plan mode is offered only if --mode lists it.
func parseCLIOutputCatalog(modelsOutput, help string) service.Capabilities {
	efforts := parseCLIChoices(cliEffortChoicesPattern, help)
	reasoning := make([]service.CapabilityOption, 0, len(efforts)+1)
	if len(efforts) > 0 {
		reasoning = append(reasoning, service.AutoOption())
		for _, effort := range efforts {
			reasoning = append(reasoning, service.CapabilityOption{Value: effort, Label: capabilityLabel(effort)})
		}
	}
	modelIDs, windows, labels := parseCLIModels(modelsOutput)
	models := make([]service.ModelCapability, 0, len(modelIDs))
	for _, id := range modelIDs {
		label := labels[id]
		if label == "" {
			label = id
		}
		models = append(models, service.ModelCapability{
			ID: id, Label: label, ContextWindowTokens: windows[id], ReasoningEfforts: append([]service.CapabilityOption(nil), reasoning...),
		})
	}
	modes := parseCLIChoices(cliModeChoicesPattern, help)
	return service.Capabilities{
		Provider:    service.ProviderAntigravity,
		Label:       "Antigravity",
		Source:      service.CapabilitySourceLive,
		Models:      service.WithAutoModel(models, "Antigravity default"),
		Modes:       service.ProviderModes(containsCLIChoice(modes, string(service.RunModePlan))),
		DefaultMode: service.RunModeDefault,
	}
}

// parseCLIModels returns the unique model IDs in `agy models` output, in
// order, their context windows, and their labels. JSON output names each
// model by the first usable of displayName, name, model, and id, with its
// contextWindow (else inputTokenLimit). Plain-text output is read one model
// per line, skipping headings, usage, and sign-in messages and stripping list
// markers; it gives no context windows. A line holding a tab, as agy 1.5.29
// prints them ("gemini-4-hydrogen-high<TAB>Gemini 4 Hydrogen (High)"), is the
// ID --model takes, then its label; any other line is both.
func parseCLIModels(output string) ([]string, map[string]int, map[string]string) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil, nil
	}
	var jsonObject struct {
		Models []struct {
			ID              string `json:"id"`
			Model           string `json:"model"`
			Name            string `json:"name"`
			DisplayName     string `json:"displayName"`
			ContextWindow   int    `json:"contextWindow"`
			InputTokenLimit int    `json:"inputTokenLimit"`
		} `json:"models"`
	}
	if strings.HasPrefix(trimmed, "{") && json.Unmarshal([]byte(trimmed), &jsonObject) == nil {
		ids := make([]string, 0, len(jsonObject.Models))
		windows := make(map[string]int)
		for _, model := range jsonObject.Models {
			id := firstCLIModelID(model.DisplayName, model.Name, model.Model, model.ID)
			if id != "" {
				ids = append(ids, id)
				windows[id] = model.ContextWindow
				if windows[id] == 0 {
					windows[id] = model.InputTokenLimit
				}
			}
		}
		return uniqueCLIModels(ids), windows, nil
	}

	ids := make([]string, 0)
	labels := make(map[string]string)
	for _, line := range strings.Split(trimmed, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		if line == "" || strings.Contains(lower, "sign in") || strings.Contains(lower, "available model") ||
			strings.HasPrefix(lower, "usage") || strings.HasPrefix(lower, "flags") ||
			strings.EqualFold(line, "model") || strings.HasPrefix(line, "---") {
			continue
		}
		line = strings.TrimLeft(line, "*-•>✓ ")
		name, label, _ := strings.Cut(line, "\t")
		if id := normalizeCLIModel(name); id != "" {
			ids = append(ids, id)
			if label = normalizeCLIModel(label); label != "" && labels[id] == "" {
				labels[id] = label
			}
		}
	}
	return uniqueCLIModels(ids), nil, labels
}

// parseCLIChoices returns the choices listed in parentheses for the flag that
// pattern matches in help text, such as "(low|medium|high)", split on "|",
// commas, or spaces, normalized, and de-duplicated. It returns nil if the flag
// is not found.
func parseCLIChoices(pattern *regexp.Regexp, input string) []string {
	match := pattern.FindStringSubmatch(input)
	if len(match) < 2 {
		return nil
	}
	return uniqueCLIValues(strings.FieldsFunc(match[1], func(r rune) bool {
		return r == '|' || r == ',' || r == ' '
	}))
}

// uniqueCLIValues returns values normalized as capability values, in order,
// dropping unsafe and repeated ones.
func uniqueCLIValues(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = service.NormalizeCapabilityValue(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

// uniqueCLIModels returns values normalized as model IDs, in order, dropping
// unsafe and repeated ones.
func uniqueCLIModels(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeCLIModel(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

// firstCLIModelID returns the first of values that is a safe model ID after
// normalization, or "" if none is.
func firstCLIModelID(values ...string) string {
	for _, value := range values {
		if safe := normalizeCLIModel(value); safe != "" {
			return safe
		}
	}
	return ""
}

// normalizeCLIModel returns value trimmed of surrounding space, or "" when it
// is empty, longer than 256 bytes, or contains control characters, so the
// result is safe to use as a model ID and a --model argument.
func normalizeCLIModel(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 256 {
		return ""
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return value
}

// containsCLIChoice reports whether values contains target, ignoring case.
func containsCLIChoice(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}

// capabilityLabel turns an effort value into a display label by capitalizing
// each word separated by "-" or "_" and joining them with spaces.
func capabilityLabel(value string) string {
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
