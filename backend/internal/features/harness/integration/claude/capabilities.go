package claude

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// effortDiscoveryResult carries the outcome of the /effort probe that
// capabilities runs alongside the model catalog query.
type effortDiscoveryResult struct {
	options []service.CapabilityOption
	err     error
}

// claudeModelVersionPattern matches a model family and version in a label,
// such as "Opus 4.8".
var claudeModelVersionPattern = regexp.MustCompile(`(?i)\b(fable|opus|sonnet|haiku)\s+(\d+)(?:\.(\d+))?`)

// contextLabel matches the context window a model label names, such as
// "200k context".
var contextLabel = regexp.MustCompile(`(?i)([0-9]+)([mk]?)\s+context`)

// capabilities asks claude on machine for its model catalog and effort
// choices. The effort probe runs in parallel with the catalog, so detecting
// Ultracode adds no startup delay, and falls back to --help. When the
// catalog cannot be read it returns the built-in models with a warning and
// the error; other gaps only set a warning.
func capabilities(ctx context.Context, machine adapter.Machine) (service.Capabilities, error) {
	effortDone := make(chan effortDiscoveryResult, 1)
	go func() {
		options, err := queryEffortOptions(ctx, machine)
		effortDone <- effortDiscoveryResult{options: options, err: err}
	}()
	catalog, fullyResolved, catalogErr := queryModelCatalog(ctx, machine)
	effortResult := <-effortDone
	reasoning, effortErr := effortResult.options, effortResult.err
	if effortErr != nil || len(reasoning) == 0 {
		reasoning = queryHelpEffortOptions(ctx, machine)
	}
	if catalogErr != nil {
		caps := buildCapabilities(fallbackModelCatalog(), reasoning)
		caps.Warning = "Claude model catalog could not be read from the CLI"
		return caps, fmt.Errorf("claude capability discovery: %w", catalogErr)
	}
	caps := buildCapabilities(catalog, reasoning)
	if effortErr != nil || len(reasoning) == 0 {
		caps.Warning = "Claude effort levels could not be read from the CLI"
	}
	if !fullyResolved {
		caps.Warning = "Some Claude model versions could not be resolved by the CLI"
	}
	return caps, nil
}

// queryHelpEffortOptions reads the effort levels `claude --help` lists, the
// fallback when /effort fails. It returns nil when the help text lists
// none; command errors are ignored.
func queryHelpEffortOptions(ctx context.Context, machine adapter.Machine) []service.CapabilityOption {
	help, _ := machine.CombinedOutput(ctx, "--help")
	return parseHelpEfforts(string(help))
}

// buildCapabilities turns a model catalog and the provider-wide effort choices
// into Claude's capabilities: an Auto model for the CLI's default, then one
// model per selection with its context window, the effort choices it supports
// and, where available, Fast mode. Empty reasoning uses the built-in levels.
func buildCapabilities(catalog claudeModelCatalog, reasoning []service.CapabilityOption) service.Capabilities {
	if len(reasoning) == 0 {
		reasoning = fallbackReasoningOptions()
	}
	models := make([]service.ModelCapability, 0, len(catalog.Selections)+1)
	models = append(models, service.ModelCapability{
		ContextWindowTokens: claudeContextWindow("", catalog.DefaultLabel),
		ID:                  "",
		Label:               autoModelLabel(catalog.DefaultLabel),
		Description:         "Use the model selected by Claude Code for this account",
		ReasoningEfforts:    reasoningOptionsForModel(reasoning, catalog.DefaultLabel),
		ServiceTiers:        fastModeOptions(),
	})
	for _, selection := range catalog.Selections {
		model := service.ModelCapability{
			ContextWindowTokens: claudeContextWindow(selection.ID, selection.Label),
			ID:                  selection.ID,
			Label:               selection.Label,
			Description:         selection.Description,
			ReasoningEfforts:    reasoningOptionsForModel(reasoning, selection.Label),
		}
		if supportsFastMode(selection.ID) {
			model.ServiceTiers = fastModeOptions()
		}
		models = append(models, model)
	}
	return service.Capabilities{
		Provider:    service.ProviderClaude,
		Label:       "Claude",
		Source:      catalog.Source,
		Models:      models,
		Modes:       service.ProviderModes(true),
		DefaultMode: service.RunModeDefault,
	}
}

// reasoningOptionsForModel turns Claude Code's provider-wide /effort choices
// (or the --help fallback) into per-model choices. Ultracode is a session
// setting layered on xhigh rather than an API effort level, so it is offered
// only when the resolved model supports xhigh.
func reasoningOptionsForModel(
	options []service.CapabilityOption,
	modelLabel string,
) []service.CapabilityOption {
	supportsEffort, supportsXHigh, knownModel := claudeModelEffortSupport(modelLabel)
	if knownModel && !supportsEffort {
		return []service.CapabilityOption{}
	}

	result := make([]service.CapabilityOption, 0, len(options)+1)
	hasXHigh := false
	hasUltracode := false
	for _, option := range options {
		switch option.Value {
		case ultracodeEffort:
			hasUltracode = true
			// Re-add it below only for a compatible model. This also prevents a
			// future provider-wide response from applying it to every model.
			continue
		case "xhigh":
			if knownModel && !supportsXHigh {
				continue
			}
			hasXHigh = true
		}
		result = append(result, option)
	}
	if supportsXHigh && hasXHigh && hasUltracode {
		result = append(result, service.CapabilityOption{
			Value:       ultracodeEffort,
			Label:       "Ultracode",
			Description: "XHigh effort with automatic dynamic-workflow orchestration (session only)",
		})
	}
	return result
}

// claudeModelEffortSupport reports whether every Claude model named in a model
// label accepts an effort setting and the xhigh level. known is false when
// the label names no recognizable model and version.
func claudeModelEffortSupport(label string) (supportsEffort, supportsXHigh, known bool) {
	matches := claudeModelVersionPattern.FindAllStringSubmatch(label, -1)
	for _, match := range matches {
		major, majorErr := strconv.Atoi(match[2])
		minor := 0
		var minorErr error
		if match[3] != "" {
			minor, minorErr = strconv.Atoi(match[3])
		}
		if majorErr != nil || minorErr != nil {
			continue
		}

		modelEffort, modelXHigh := modelVersionEffortSupport(
			strings.ToLower(match[1]),
			major,
			minor,
		)
		if !known {
			supportsEffort = modelEffort
			supportsXHigh = modelXHigh
			known = true
			continue
		}
		// Composite selections such as opusplan must be compatible across
		// every model Claude Code may use for that selection.
		supportsEffort = supportsEffort && modelEffort
		supportsXHigh = supportsXHigh && modelXHigh
	}
	return supportsEffort, supportsXHigh, known
}

// modelVersionEffortSupport reports whether one model family and version
// accepts an effort setting and whether it accepts xhigh.
func modelVersionEffortSupport(family string, major, minor int) (bool, bool) {
	switch family {
	case "fable":
		return major >= 5, major >= 5
	case "opus":
		if major >= 5 {
			return true, true
		}
		if major == 4 && minor >= 7 {
			return true, true
		}
		return major == 4 && minor == 6, false
	case "sonnet":
		if major >= 5 {
			return true, true
		}
		return major == 4 && minor == 6, false
	case "haiku":
		return false, false
	default:
		return false, false
	}
}

// fallbackReasoningOptions returns the built-in effort choices, Auto then low
// through max, used when the CLI lists none.
func fallbackReasoningOptions() []service.CapabilityOption {
	reasoning := []service.CapabilityOption{service.AutoOption()}
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
		reasoning = append(reasoning, service.CapabilityOption{Value: effort, Label: optionLabel(effort)})
	}
	return reasoning
}

// fastModeOptions returns the service tiers offered for a model that can use
// Claude Fast mode: Auto and Fast.
func fastModeOptions() []service.CapabilityOption {
	return []service.CapabilityOption{
		service.AutoOption(),
		{
			Value:       fastServiceTier,
			Label:       "Fast",
			Description: "Use Claude Fast mode for lower latency at a higher token cost",
		},
	}
}

// supportsFastMode reports whether a model selection can use Fast mode; only
// opus can, with or without the [1m] suffix.
func supportsFastMode(model string) bool {
	model = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(model)), "[1m]")
	return model == "opus"
}

// autoModelLabel returns the label of the Auto model entry, naming the model
// the CLI uses by default when it is known.
func autoModelLabel(resolved string) string {
	resolved = strings.TrimSpace(resolved)
	if resolved == "" {
		return "Auto"
	}
	return "Auto · " + resolved
}

// claudeContextWindow returns a model selection's context window in tokens:
// 1M for a [1m] selection, otherwise the size its label names (such as
// "200k context"), else the window Anthropic publishes for the model the
// label names (publishedContextWindow), or 0 when unknown. For opusplan it
// is the smaller window of its plan and default models.
func claudeContextWindow(id, label string) int {
	if id == "opusplan" {
		// Both models must fit when the CLI transitions from planning to execution.
		first, second, ok := strings.Cut(label, " (Plan) · ")
		if !ok {
			return 0
		}
		return min(claudeContextWindow("", first), claudeContextWindow("", second))
	}
	if strings.HasSuffix(strings.ToLower(id), "[1m]") {
		return 1_000_000
	}
	match := contextLabel.FindStringSubmatch(label)
	if match == nil {
		return publishedContextWindow(label)
	}
	n, err := strconv.Atoi(match[1])
	if err != nil || n > 10_000_000 {
		return 0
	}
	switch strings.ToLower(match[2]) {
	case "k":
		n *= 1000
	case "m":
		n *= 1_000_000
	}
	return n
}

// publishedContextWindow returns the context window Anthropic publishes for
// the model a label names, such as "Sonnet 5.5", or 0 for a model it does
// not know. Claude Code's labels stopped naming the window, so without this
// a handoff to Claude could not be measured. Per Anthropic's model overview
// (platform.claude.com/docs/en/about-claude/models/overview, December
// 2026), every model from version 5 on, Opus 4.6 and later, and Sonnet 4.6
// have 1M tokens; older Opus, Sonnet, and Haiku models have 200k.
func publishedContextWindow(label string) int {
	match := claudeModelVersionPattern.FindStringSubmatch(label)
	if match == nil {
		return 0
	}
	family := strings.ToLower(match[1])
	major, err := strconv.Atoi(match[2])
	if err != nil {
		return 0
	}
	minor, _ := strconv.Atoi(match[3])
	switch {
	case major >= 5:
		return longContextWindow
	case major == 4 && minor >= 6 && (family == "opus" || family == "sonnet"):
		return longContextWindow
	default:
		return standardContextWindow
	}
}
