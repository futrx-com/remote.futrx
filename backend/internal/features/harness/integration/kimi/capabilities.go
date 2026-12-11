package kimi

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// fallbackCapabilities returns the static Kimi catalog used when the CLI
// cannot be queried: only the provider-default model and Default mode.
func fallbackCapabilities() service.Capabilities {
	return service.Capabilities{
		Provider:    service.ProviderKimi,
		Label:       "Kimi",
		Source:      service.CapabilitySourceFallback,
		Models:      service.WithAutoModel(nil, autoModelLabel),
		Modes:       service.ProviderModes(false),
		DefaultMode: service.RunModeDefault,
	}
}
