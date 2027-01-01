package vendors

import "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"

// Catalog returns every vendor Remote knows, in the order clients list
// them. Each one's endpoints, models, and settings follow its own guides to
// using Claude Code and Codex. A Responses endpoint is listed only where
// the vendor documents the Responses API and the fields Codex sends;
// subscription plans whose terms allow only interactive use are left out,
// since Remote runs the CLIs unattended.
func Catalog() []Vendor {
	return []Vendor{
		openRouter(), anthropicAPI(), openAIAPI(), xAI(),
		miniMax(), glm(), DeepSeek(), kimi(),
		vercel(), together(), fireworks(), deepInfra(), novita(), huggingFace(), ollama(),
		stepFun(), miMo(), longCat(), siliconFlow(),
		miniMaxChina(), glmChina(), kimiChina(),
	}
}

// miniMax runs MiniMax's models with a pay-as-you-go or a Token Plan key,
// and reads a Token Plan key's limits
// (https://platform.minimax.io/docs/m-plan/claude-code,
// https://platform.minimax.io/docs/m-plan/codex). MiniMax compacts at half
// the window in Claude Code. Its Responses API takes no "none" effort, and
// Codex sends none.
func miniMax() Vendor {
	return Vendor{
		ID:          "minimax",
		Label:       "MiniMax",
		KeyLabel:    "MiniMax API key",
		KeyURL:      "https://platform.minimax.io/user-center/basic-information/interface-key",
		KeyURLLabel: "Get a MiniMax API key",
		KeyVariable: "MINIMAX_API_KEY",
		CheckKey:    Bearer("https://api.minimax.io/v1/models"),
		Models: []Model{
			{ID: "MiniMax-M4", ContextWindow: 1_000_000, Images: true},
			{ID: "MiniMax-M3.1-Flash", ContextWindow: 1_000_000, Images: true},
			{ID: "MiniMax-M3", ContextWindow: 1_000_000, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.minimax.io/anthropic",
			FastModel: "MiniMax-M4",
			Env:       []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=524288", "CLAUDE_CODE_EFFORT_LEVEL=max"},
		},
		Responses: &Responses{BaseURL: "https://api.minimax.io/v1"},
		Quota:     TokenPlanQuota(miniMaxTokenPlanURL),
	}
}

// glm runs Z.ai's GLM models (https://docs.z.ai/devpack/tool/claude,
// https://docs.z.ai/devpack/tool/codex). Z.ai has no endpoint to read with
// a key, so a key is checked with a message request it refuses.
func glm() Vendor {
	return Vendor{
		ID:          "glm",
		Label:       "GLM",
		KeyLabel:    "Z.ai API key",
		KeyURL:      "https://z.ai/manage-apikey/apikey-list",
		KeyURLLabel: "Get a Z.ai API key",
		KeyVariable: "ZAI_API_KEY",
		CheckKey:    Messages("https://api.z.ai/api/anthropic", "glm-5.3-flash"),
		Models: []Model{
			{ID: "glm-5.4", Label: "GLM-5.4", ContextWindow: 1_000_000, Images: true},
			{ID: "glm-5.3", Label: "GLM-5.3", ContextWindow: 1_000_000},
			{ID: "glm-5.3-flash", Label: "GLM-5.3-Flash", ContextWindow: 1_000_000, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.z.ai/api/anthropic",
			FastModel: "glm-5.3-flash",
			Env:       []string{"API_TIMEOUT_MS=3000000"},
		},
		Responses:       &Responses{BaseURL: "https://api.z.ai/api/v1"},
		LimitResetGuide: glmResetCards(glmResetCardsURL),
	}
}

// glmResetCards points to ZCode, the only place a GLM Coding Plan's reset
// cards can be used. A key cannot list them, and a login that is only a key
// gets none.
func glmResetCards(url string) *adapter.LimitResetGuide {
	return &adapter.LimitResetGuide{
		Note:  "Use GLM Coding Plan reset cards in the ZCode app.",
		URL:   url,
		Label: "How to use one",
	}
}

// DeepSeek runs DeepSeek's models
// (https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code,
// https://api-docs.deepseek.com/quick_start/agent_integrations/codex).
func DeepSeek() Vendor {
	return Vendor{
		ID:          "deepseek",
		Label:       "DeepSeek",
		KeyLabel:    "DeepSeek API key",
		KeyURL:      "https://platform.deepseek.com/api_keys",
		KeyURLLabel: "Get a DeepSeek API key",
		KeyVariable: "DEEPSEEK_API_KEY",
		CheckKey:    Bearer("https://api.deepseek.com/models"),
		Models: []Model{
			{ID: "deepseek-flash", Label: "DeepSeek Flash", ContextWindow: 1_000_000, Images: true},
			{ID: "deepseek-v4-pro", Label: "DeepSeek V4 Pro", ContextWindow: 1_000_000},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.deepseek.com/anthropic",
			FastModel: "deepseek-flash",
			Env:       []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=786432", "CLAUDE_CODE_EFFORT_LEVEL=max"},
		},
		Responses: &Responses{BaseURL: "https://api.deepseek.com"},
	}
}

// kimi runs Moonshot's Kimi models with a Kimi platform key
// (https://platform.kimi.ai/docs/guide/claude-code-kimi,
// https://platform.kimi.ai/docs/guide/codex-kimi); a Kimi Code
// subscription works only with the Kimi harness.
func kimi() Vendor {
	return Vendor{
		ID:          "kimi",
		Label:       "Kimi",
		KeyLabel:    "Kimi platform API key",
		KeyURL:      "https://platform.kimi.ai/console/api-keys",
		KeyURLLabel: "Get a Kimi platform API key",
		KeyVariable: "MOONSHOT_API_KEY",
		CheckKey:    Bearer("https://api.moonshot.ai/v1/models"),
		Models: []Model{
			{ID: "kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "kimi-k3.1-pro-highspeed", Label: "Kimi K3.1 Pro Highspeed", ContextWindow: 1_048_576, Images: true},
			{ID: "kimi-k3", Label: "Kimi K3", ContextWindow: 1_048_576, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.moonshot.ai/anthropic",
			FastModel: "kimi-k3.1-pro-highspeed",
			Env:       []string{"CLAUDE_CODE_EFFORT_LEVEL=max"},
		},
		Responses: &Responses{BaseURL: "https://api.moonshot.ai/v1"},
	}
}
