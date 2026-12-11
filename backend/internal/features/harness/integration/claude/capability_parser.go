package claude

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

var (
	effortPattern        = regexp.MustCompile(`(?is)--effort\s+<level>.*?\(([^)]*)\)`)
	effortCommandPattern = regexp.MustCompile(`(?is)/effort\s+<([^>]+)>`)
)

// parseHelpEfforts returns the effort choices `claude --help` lists for
// --effort, or nil when it lists none.
func parseHelpEfforts(help string) []service.CapabilityOption {
	efforts := parseHelpChoiceValues(effortPattern, help)
	return reasoningOptions(efforts)
}

// parseEffortCommandOptions returns the effort choices in the /effort
// command's usage text (/effort <a|b|...>), or nil when it lists none.
func parseEffortCommandOptions(output string) []service.CapabilityOption {
	efforts := parseHelpChoiceValues(effortCommandPattern, output)
	return reasoningOptions(efforts)
}

// reasoningOptions turns effort values into capability options led by Auto,
// skipping a listed "auto". It returns nil when there are no values.
func reasoningOptions(efforts []string) []service.CapabilityOption {
	if len(efforts) == 0 {
		return nil
	}
	reasoning := []service.CapabilityOption{service.AutoOption()}
	for _, effort := range efforts {
		if effort == "auto" {
			continue
		}
		reasoning = append(reasoning, service.CapabilityOption{
			Value: effort,
			Label: optionLabel(effort),
		})
	}
	return reasoning
}

// parseHelpChoiceValues extracts the choice list pattern captures from help
// text and splits it on commas, pipes and spaces into unique values.
func parseHelpChoiceValues(pattern *regexp.Regexp, input string) []string {
	match := pattern.FindStringSubmatch(input)
	if len(match) < 2 {
		return nil
	}
	parts := strings.FieldsFunc(match[1], func(r rune) bool {
		return r == ',' || r == '|' || unicode.IsSpace(r)
	})
	return uniqueHelpValues(parts)
}

// uniqueHelpValues unquotes and normalizes each value, dropping empty and
// repeated ones while keeping the first-seen order.
func uniqueHelpValues(values []string) []string {
	seen := make(map[string]bool)
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = service.NormalizeCapabilityValue(strings.Trim(value, "'\""))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

// optionLabel returns the display label of an effort value: "XHigh" for xhigh,
// otherwise its dash- or underscore-separated words capitalized and joined
// with spaces.
func optionLabel(value string) string {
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
