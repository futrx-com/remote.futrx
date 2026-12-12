package withcodex

import "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendorkey"

// Vendors returns the vendors whose models Remote runs in Codex, besides
// MiniMax, in the order clients list them. Each one's endpoint and models
// follow its own guide to using Codex.
func Vendors() []Vendor {
	return []Vendor{glm(), deepSeek(), kimi()}
}

// glm runs Z.ai's GLM models (https://docs.z.ai/devpack/tool/codex). Z.ai
// has no endpoint to read with a key, so a key is checked with a message
// request its Anthropic-compatible endpoint refuses.
func glm() Vendor {
	return Vendor{
		ID:          "glm",
		Label:       "GLM",
		BaseURL:     "https://api.z.ai/api/v1",
		KeyVariable: "ZAI_API_KEY",
		KeyLabel:    "Z.ai API key",
		KeyURL:      "https://z.ai/manage-apikey/apikey-list",
		KeyURLLabel: "Get a Z.ai API key",
		CheckKey:    vendorkey.Messages("https://api.z.ai/api/anthropic", "glm-5.3-flash"),
		Models: []Model{
			{ID: "glm-5.4", Label: "GLM-5.4", ContextWindow: 1_000_000, Images: true},
			{ID: "glm-5.3", Label: "GLM-5.3", ContextWindow: 1_000_000},
			{ID: "glm-5.3-flash", Label: "GLM-5.3-Flash", ContextWindow: 1_000_000, Images: true},
		},
	}
}

// deepSeek runs DeepSeek's models
// (https://api-docs.deepseek.com/quick_start/agent_integrations/codex).
func deepSeek() Vendor {
	return Vendor{
		ID:          "deepseek",
		Label:       "DeepSeek",
		BaseURL:     "https://api.deepseek.com",
		KeyVariable: "DEEPSEEK_API_KEY",
		KeyLabel:    "DeepSeek API key",
		KeyURL:      "https://platform.deepseek.com/api_keys",
		KeyURLLabel: "Get a DeepSeek API key",
		CheckKey:    vendorkey.Bearer("https://api.deepseek.com/models"),
		Models: []Model{
			{ID: "deepseek-flash", Label: "DeepSeek Flash", ContextWindow: 1_000_000, Images: true},
			{ID: "deepseek-v4-pro", Label: "DeepSeek V4 Pro", ContextWindow: 1_000_000},
		},
	}
}

// kimi runs Moonshot's Kimi models with a Kimi platform key
// (https://platform.kimi.ai/docs/guide/codex-kimi).
func kimi() Vendor {
	return Vendor{
		ID:          "kimi",
		Label:       "Kimi",
		BaseURL:     "https://api.moonshot.ai/v1",
		KeyVariable: "MOONSHOT_API_KEY",
		KeyLabel:    "Kimi platform API key",
		KeyURL:      "https://platform.kimi.ai/console/api-keys",
		KeyURLLabel: "Get a Kimi platform API key",
		CheckKey:    vendorkey.Bearer("https://api.moonshot.ai/v1/models"),
		Models: []Model{
			{ID: "kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "kimi-k3.1-pro-highspeed", Label: "Kimi K3.1 Pro Highspeed", ContextWindow: 1_048_576, Images: true},
			{ID: "kimi-k3", Label: "Kimi K3", ContextWindow: 1_048_576, Images: true},
		},
	}
}
