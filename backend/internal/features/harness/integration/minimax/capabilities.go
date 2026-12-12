package minimax

import (
	"strconv"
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

// miniMaxViewsImages reports whether model takes image input: MiniMax-M3 and
// later models do (text, image, and video), and the text-only M2 and older
// ones do not. A model whose generation cannot be read is assumed to.
func miniMaxViewsImages(model string) bool {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(model)), miniMaxModelPrefix)
	if !ok {
		return true
	}
	digits := rest
	if end := strings.IndexFunc(rest, func(r rune) bool { return r < '0' || r > '9' }); end >= 0 {
		digits = rest[:end]
	}
	generation, err := strconv.Atoi(digits)
	return err != nil || generation >= miniMaxFirstImageGeneration
}
