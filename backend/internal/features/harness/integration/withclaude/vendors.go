package withclaude

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendorkey"
)

// Vendors returns the vendors whose models Remote runs in Claude Code, in
// the order clients list them. Each one's endpoint, models, and settings
// follow its own guide to using Claude Code.
func Vendors() []Vendor {
	return []Vendor{miniMax(), glm(), deepSeek(), kimi()}
}

// miniMax runs MiniMax's models, with a pay-as-you-go or a Token Plan key,
// and reads a Token Plan key's limits
// (https://platform.minimax.io/docs/m-plan/claude-code). MiniMax compacts
// at half the window.
func miniMax() Vendor {
	return Vendor{
		ID:          "minimax",
		Label:       "MiniMax",
		BaseURL:     "https://api.minimax.io/anthropic",
		KeyLabel:    "MiniMax API key",
		KeyURL:      "https://platform.minimax.io/user-center/basic-information/interface-key",
		KeyURLLabel: "Get a MiniMax API key",
		CheckKey:    vendorkey.Bearer("https://api.minimax.io/v1/models"),
		Models: []Model{
			{ID: "MiniMax-M4", ContextWindow: 1_000_000},
			{ID: "MiniMax-M3.1-Flash", ContextWindow: 1_000_000},
			{ID: "MiniMax-M3", ContextWindow: 1_000_000},
		},
		FastModel: "MiniMax-M4",
		Env:       []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=524288", "CLAUDE_CODE_EFFORT_LEVEL=max"},
		Quota:     minimax.TokenPlanQuota,
	}
}

// glm runs Z.ai's GLM models (https://docs.z.ai/devpack/tool/claude). Z.ai
// has no endpoint to read with a key, so a key is checked with a message
// request it refuses.
func glm() Vendor {
	const baseURL = "https://api.z.ai/api/anthropic"
	return Vendor{
		ID:          "glm",
		Label:       "GLM",
		BaseURL:     baseURL,
		KeyLabel:    "Z.ai API key",
		KeyURL:      "https://z.ai/manage-apikey/apikey-list",
		KeyURLLabel: "Get a Z.ai API key",
		CheckKey:    vendorkey.Messages(baseURL, "glm-5.3-flash"),
		Models: []Model{
			{ID: "glm-5.4", Label: "GLM-5.4", ContextWindow: 1_000_000},
			{ID: "glm-5.3", Label: "GLM-5.3", ContextWindow: 1_000_000},
			{ID: "glm-5.3-flash", Label: "GLM-5.3-Flash", ContextWindow: 1_000_000},
		},
		FastModel: "glm-5.3-flash",
		Env:       []string{"API_TIMEOUT_MS=3000000"},
	}
}

// deepSeek runs DeepSeek's models
// (https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code).
func deepSeek() Vendor {
	return Vendor{
		ID:          "deepseek",
		Label:       "DeepSeek",
		BaseURL:     "https://api.deepseek.com/anthropic",
		KeyLabel:    "DeepSeek API key",
		KeyURL:      "https://platform.deepseek.com/api_keys",
		KeyURLLabel: "Get a DeepSeek API key",
		CheckKey:    vendorkey.Bearer("https://api.deepseek.com/models"),
		Models: []Model{
			{ID: "deepseek-flash", Label: "DeepSeek Flash", ContextWindow: 1_000_000},
			{ID: "deepseek-v4-pro", Label: "DeepSeek V4 Pro", ContextWindow: 1_000_000},
		},
		FastModel: "deepseek-flash",
		Env:       []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=786432", "CLAUDE_CODE_EFFORT_LEVEL=max"},
	}
}

// kimi runs Moonshot's Kimi models with a Kimi platform key
// (https://platform.kimi.ai/docs/guide/claude-code-kimi); a Kimi Code
// subscription key works only with the Kimi harness.
func kimi() Vendor {
	return Vendor{
		ID:          "kimi",
		Label:       "Kimi",
		BaseURL:     "https://api.moonshot.ai/anthropic",
		KeyLabel:    "Kimi platform API key",
		KeyURL:      "https://platform.kimi.ai/console/api-keys",
		KeyURLLabel: "Get a Kimi platform API key",
		CheckKey:    vendorkey.Bearer("https://api.moonshot.ai/v1/models"),
		Models: []Model{
			{ID: "kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_000_000},
			{ID: "kimi-k3.1-pro-highspeed", Label: "Kimi K3.1 Pro Highspeed", ContextWindow: 1_000_000},
			{ID: "kimi-k3", Label: "Kimi K3", ContextWindow: 1_000_000},
		},
		FastModel: "kimi-k3.1-pro-highspeed",
		Env:       []string{"CLAUDE_CODE_EFFORT_LEVEL=max"},
	}
}
