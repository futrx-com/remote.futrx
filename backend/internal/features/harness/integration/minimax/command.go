package minimax

import (
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// miniMaxConfigArgs returns the Codex -c overrides that run model through a
// MiniMax model provider: its context window, the published runtime model
// catalog, and MiniMax's Responses endpoint with the key from MINIMAX_API_KEY.
func miniMaxConfigArgs(model string) []string {
	providerID := string(service.ProviderMiniMax)
	return []string{
		"-c", `model="` + model + `"`,
		"-c", `model_provider="` + providerID + `"`,
		"-c", `model_context_window=` + strconv.Itoa(miniMaxModelContextWindow(model)),
		"-c", `model_catalog_json="` + MiniMaxContainerCatalog + `"`,
		"-c", `model_providers.` + providerID + `.name="` + MiniMaxLabel + `"`,
		"-c", `model_providers.` + providerID + `.base_url="` + MiniMaxAPIBaseURL + `"`,
		"-c", `model_providers.` + providerID + `.env_key="` + MiniMaxAPIKeyEnvironment + `"`,
		"-c", `model_providers.` + providerID + `.wire_api="` + MiniMaxWireAPI + `"`,
	}
}

// miniMaxModelContextWindow returns the context window Codex is configured
// with for model: the large window for MiniMax-M3 models, the default
// otherwise.
func miniMaxModelContextWindow(model string) int {
	if miniMaxSupportsThinkingToggle(model) {
		return MiniMaxLargeModelContextWindow
	}
	return MiniMaxDefaultModelContextWindow
}
