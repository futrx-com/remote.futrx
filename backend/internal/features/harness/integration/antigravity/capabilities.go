package antigravity

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// fallbackCapabilities returns the static Antigravity catalog used when agy
// cannot be queried: the provider-default model with Auto, Low, Medium, and
// High efforts, and Default mode only.
func fallbackCapabilities() service.Capabilities {
	reasoning := []service.CapabilityOption{service.AutoOption()}
	for _, effort := range []string{"low", "medium", "high"} {
		reasoning = append(reasoning, service.CapabilityOption{Value: effort, Label: capabilityLabel(effort)})
	}
	models := service.WithAutoModel(nil, "Antigravity default")
	models[0].ReasoningEfforts = reasoning
	return service.Capabilities{
		Provider:    service.ProviderAntigravity,
		Label:       "Antigravity",
		Source:      service.CapabilitySourceFallback,
		Models:      models,
		Modes:       service.ProviderModes(false),
		DefaultMode: service.RunModeDefault,
	}
}
