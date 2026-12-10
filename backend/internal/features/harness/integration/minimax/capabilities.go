package minimax

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// fallbackCapabilities returns the capabilities offered when MiniMax's models
// cannot be read: only the MiniMax default model, with the Default and Plan
// run modes.
func fallbackCapabilities() service.Capabilities {
	return service.Capabilities{
		Provider:    service.ProviderMiniMax,
		Label:       MiniMaxLabel,
		Source:      service.CapabilitySourceFallback,
		Models:      service.WithAutoModel(nil, MiniMaxAutoModelLabel),
		Modes:       service.ProviderModes(true),
		DefaultMode: service.RunModeDefault,
	}
}

// miniMaxReasoningCapabilities returns the reasoning options offered for model
// and its default effort, which is always Adaptive. MiniMax-M3 models offer
// Auto, Think-Off, and Adaptive; other models offer no choice.
func miniMaxReasoningCapabilities(model string) ([]service.CapabilityOption, service.ReasoningEffort) {
	if !miniMaxSupportsThinkingToggle(model) {
		return nil, MiniMaxReasoningAdaptive
	}
	return []service.CapabilityOption{
		service.AutoOption(),
		{
			Value:       MiniMaxReasoningDisabled,
			Label:       MiniMaxReasoningDisabledLabel,
			Description: MiniMaxReasoningDisabledDescription,
		},
		{
			Value:       MiniMaxReasoningAdaptive,
			Label:       MiniMaxReasoningAdaptiveLabel,
			Description: MiniMaxReasoningAdaptiveDescription,
		},
	}, MiniMaxReasoningAdaptive
}

// miniMaxReasoningEffort returns the effort a run on model uses: disabled
// thinking when model can turn thinking off and effort asks for that,
// otherwise Adaptive.
func miniMaxReasoningEffort(model string, effort service.ReasoningEffort) service.ReasoningEffort {
	if miniMaxSupportsThinkingToggle(model) &&
		strings.EqualFold(strings.TrimSpace(string(effort)), MiniMaxReasoningDisabled) {
		return MiniMaxReasoningDisabled
	}
	return MiniMaxReasoningAdaptive
}

// miniMaxSupportsThinkingToggle reports whether model is a MiniMax-M3 model,
// which can run with thinking turned off.
func miniMaxSupportsThinkingToggle(model string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "minimax-m3")
}
