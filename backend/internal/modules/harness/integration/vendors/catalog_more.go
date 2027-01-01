package vendors

// openRouter runs models through OpenRouter's gateway
// (https://openrouter.ai/docs/guides/guides/claude-code-integration,
// https://openrouter.ai/docs/guides/coding-agents/codex-cli). Claude Code
// is guaranteed only with Anthropic's models, so only those are offered
// there: the newest Sonnet and Opus releases OpenRouter lists
// (https://openrouter.ai/docs/api/api-reference/models/get-models).
func openRouter() Vendor {
	return Vendor{
		ID:          "openrouter",
		Label:       "OpenRouter",
		KeyLabel:    "OpenRouter API key",
		KeyURL:      "https://openrouter.ai/keys",
		KeyURLLabel: "Get an OpenRouter API key",
		KeyVariable: "OPENROUTER_API_KEY",
		CheckKey:    Bearer("https://openrouter.ai/api/v1/key"),
		Anthropic: &Anthropic{
			BaseURL: "https://openrouter.ai/api",
			Models: []Model{
				{ID: "anthropic/claude-sonnet-5.6", Label: "Claude Sonnet 5.6", ContextWindow: 1_000_000, Images: true},
				{ID: "anthropic/claude-opus-5.6", Label: "Claude Opus 5.6", ContextWindow: 1_000_000, Images: true},
			},
			List:      OpenRouterModelList("https://openrouter.ai/api/v1/models", "sonnet", "opus"),
			FastModel: "anthropic/claude-haiku-5.5",
		},
		Responses: &Responses{
			BaseURL: "https://openrouter.ai/api/v1",
			Models: []Model{
				{ID: "openai/gpt-6.2-sol", Label: "GPT-6.2 Sol", ContextWindow: 1_050_000, Images: true},
				{ID: "anthropic/claude-sonnet-5.5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
				{ID: "z-ai/glm-5.4", Label: "GLM-5.4", ContextWindow: 1_048_576, Images: true},
			},
		},
	}
}

// anthropicAPI runs Claude models in Claude Code with an Anthropic API
// key, billed by the token, besides the Claude harness's subscription
// (https://platform.claude.com/docs/en/api/overview). The key is sent as a
// bearer token. It offers the newest Opus, Sonnet, and Fable releases the
// key can use (https://platform.claude.com/docs/en/api/models/list).
func anthropicAPI() Vendor {
	return Vendor{
		ID:          "anthropic",
		Label:       "Anthropic API",
		KeyLabel:    "Anthropic API key",
		KeyURL:      "https://platform.claude.com/keys/api-keys",
		KeyURLLabel: "Get an Anthropic API key",
		CheckKey:    Messages("https://api.anthropic.com", "claude-haiku-5-5"),
		// The models offered when the list cannot be read. The 5.6 models
		// need Claude Code 2.1.354 or later. The 5.5 models stay for
		// organizations that cannot use 5.6 yet, such as those with zero
		// data retention.
		Models: []Model{
			{ID: "claude-opus-5-6", Label: "Claude Opus 5.6", ContextWindow: 1_000_000, Images: true},
			{ID: "claude-sonnet-5-6", Label: "Claude Sonnet 5.6", ContextWindow: 1_000_000, Images: true},
			{ID: "claude-fable-5-2", Label: "Claude Fable 5.2", ContextWindow: 1_000_000, Images: true},
			{ID: "claude-opus-5-5", Label: "Claude Opus 5.5", ContextWindow: 1_000_000, Images: true},
			{ID: "claude-sonnet-5-5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.anthropic.com",
			List:      AnthropicModelList("https://api.anthropic.com/v1/models", "opus", "sonnet", "fable"),
			FastModel: "claude-haiku-5-5",
		},
	}
}

// openAIAPI runs OpenAI's models in Codex with an OpenAI API key, billed by
// the token, besides the Codex harness's ChatGPT sign-in
// (https://developers.openai.com/api/docs/models). The windows are the
// ones Codex itself defaults to, which longer prompts would pay more past.
func openAIAPI() Vendor {
	return Vendor{
		ID:          "openai",
		Label:       "OpenAI API",
		KeyLabel:    "OpenAI API key",
		KeyURL:      "https://platform.openai.com/api-keys",
		KeyURLLabel: "Get an OpenAI API key",
		// Not OPENAI_API_KEY, which every Codex harness removes.
		KeyVariable: "REMOTE_OPENAI_API_KEY",
		CheckKey:    Bearer("https://api.openai.com/v1/models"),
		Models: []Model{
			{ID: "gpt-6.3-astra", Label: "GPT-6.3 Astra", ContextWindow: 272_000, Images: true},
			{ID: "gpt-6.2-sol", Label: "GPT-6.2 Sol", ContextWindow: 500_000, Images: true},
			{ID: "gpt-6.1-terra", Label: "GPT-6.1 Terra", ContextWindow: 272_000, Images: true},
		},
		Responses: &Responses{BaseURL: "https://api.openai.com/v1"},
	}
}

// xAI runs Grok models in Codex
// (https://docs.grok.com/developers/rest-api-reference/inference/responses);
// its Anthropic-compatible endpoint is deprecated.
func xAI() Vendor {
	return Vendor{
		ID:          "xai",
		Label:       "xAI",
		KeyLabel:    "xAI API key",
		KeyURL:      "https://console.x.ai/team/default/api-keys",
		KeyURLLabel: "Get an xAI API key",
		KeyVariable: "XAI_API_KEY",
		CheckKey:    Bearer("https://api.x.ai/v1/models"),
		Models: []Model{
			{ID: "grok-4.7", Label: "Grok 4.7", ContextWindow: 500_000, Images: true},
			{ID: "grok-4.6", Label: "Grok 4.6", ContextWindow: 500_000, Images: true},
			{ID: "grok-4.3", Label: "Grok 4.3", ContextWindow: 1_000_000, Images: true},
		},
		Responses: &Responses{BaseURL: "https://api.x.ai/v1"},
	}
}

// vercel runs models through Vercel's AI Gateway
// (https://vercel.com/docs/ai-gateway/coding-agents/claude-code,
// https://vercel.com/docs/ai-gateway/coding-agents/codex). Keys belong to
// a Vercel team.
func vercel() Vendor {
	return Vendor{
		ID:          "vercel",
		Label:       "Vercel AI Gateway",
		KeyLabel:    "Vercel AI Gateway API key",
		KeyURL:      "https://vercel.com/d?to=%2F%5Bteam%5D%2F%7E%2Fai-gateway%2Fapi-keys",
		KeyURLLabel: "Get a Vercel AI Gateway API key",
		KeyVariable: "AI_GATEWAY_API_KEY",
		CheckKey:    Bearer("https://ai-gateway.vercel.sh/v1/credits"),
		Anthropic: &Anthropic{
			BaseURL: "https://ai-gateway.vercel.sh/claude-code",
			Models: []Model{
				{ID: "anthropic/claude-sonnet-5.5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
				{ID: "anthropic/claude-opus-5.5", Label: "Claude Opus 5.5", ContextWindow: 1_000_000, Images: true},
			},
			FastModel: "anthropic/claude-haiku-5.5",
		},
		Responses: &Responses{
			BaseURL: "https://ai-gateway.vercel.sh/codex/v1",
			Models: []Model{
				{ID: "openai/gpt-6-astra", Label: "GPT-6 Astra", ContextWindow: 1_050_000, Images: true},
				{ID: "anthropic/claude-sonnet-5.5", Label: "Claude Sonnet 5.5", ContextWindow: 1_000_000, Images: true},
			},
		},
	}
}

// together runs open models on Together AI
// (https://docs.together.ai/docs/inference/messages-api.md,
// https://docs.together.ai/docs/inference/responses-api.md): the models
// it supports on both APIs.
func together() Vendor {
	return Vendor{
		ID:          "together",
		Label:       "Together AI",
		KeyLabel:    "Together AI API key",
		KeyURL:      "https://api.together.ai/settings/projects/~current/api-keys",
		KeyURLLabel: "Get a Together AI API key",
		KeyVariable: "TOGETHER_API_KEY",
		CheckKey:    Bearer("https://api.together.ai/v1/models"),
		Models: []Model{
			{ID: "moonshotai/Kimi-K3.1-Pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "zai-org/GLM-5.3", Label: "GLM-5.3", ContextWindow: 1_048_575},
			{ID: "deepseek-ai/DeepSeek-V4.1-Flash-1017", Label: "DeepSeek V4.1 Flash", ContextWindow: 1_000_000},
		},
		Anthropic: &Anthropic{BaseURL: "https://api.together.ai", FastModel: "zai-org/GLM-5.3-Flash"},
		Responses: &Responses{BaseURL: "https://api.together.ai/v1"},
	}
}

// fireworks runs open models on Fireworks AI in Claude Code
// (https://docs.fireworks.ai/nexus/manual-setup.md). Its Responses API
// takes no include field but logprobs, which Codex sends otherwise, so it
// offers no Codex harness. Subscription (Nexus) keys reach only its auto
// model; a platform key reaches these.
func fireworks() Vendor {
	return Vendor{
		ID:          "fireworks",
		Label:       "Fireworks AI",
		KeyLabel:    "Fireworks AI API key",
		KeyURL:      "https://app.fireworks.ai/settings/users/api-keys",
		KeyURLLabel: "Get a Fireworks AI API key",
		CheckKey:    Bearer("https://api.fireworks.ai/inference/v1/models"),
		Models: []Model{
			{ID: "accounts/fireworks/models/kimi-k3", Label: "Kimi K3", ContextWindow: 1_040_000, Images: true},
			{ID: "accounts/fireworks/models/glm-5p3", Label: "GLM-5.3", ContextWindow: 1_040_000},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.fireworks.ai/inference",
			FastModel: "accounts/fireworks/models/glm-5p3",
			Env:       []string{"ENABLE_TOOL_SEARCH=true"},
		},
	}
}

// deepInfra runs open models on DeepInfra
// (https://docs.deepinfra.com/integrations/anthropic,
// https://docs.deepinfra.com/apis/responses). Every model slot Claude Code
// has is mapped, since an unmapped one falls back to Claude models DeepInfra
// resells.
func deepInfra() Vendor {
	return Vendor{
		ID:          "deepinfra",
		Label:       "DeepInfra",
		KeyLabel:    "DeepInfra API key",
		KeyURL:      "https://deepinfra.com/dash/keys",
		KeyURLLabel: "Get a DeepInfra API key",
		KeyVariable: "DEEPINFRA_API_KEY",
		CheckKey:    Bearer("https://api.deepinfra.com/v1/me"),
		Models: []Model{
			{ID: "deepseek-ai/DeepSeek-V4.1-Flash-1017", Label: "DeepSeek V4.1 Flash", ContextWindow: 1_048_576, Images: true},
			{ID: "moonshotai/Kimi-K3", Label: "Kimi K3", ContextWindow: 1_048_576, Images: true},
			{ID: "zai-org/GLM-5.3", Label: "GLM-5.3", ContextWindow: 1_048_576},
		},
		Anthropic: &Anthropic{BaseURL: "https://api.deepinfra.com/anthropic", FastModel: "deepseek-ai/DeepSeek-V4.1-Flash-1017"},
		Responses: &Responses{BaseURL: "https://api.deepinfra.com/v1/openai"},
	}
}

// novita runs open models on Novita AI
// (https://novita.ai/docs/guides/claude-code,
// https://docs.novita.ai/guides/codex).
func novita() Vendor {
	return Vendor{
		ID:          "novita",
		Label:       "Novita AI",
		KeyLabel:    "Novita AI API key",
		KeyURL:      "https://novita.ai/settings/key-management",
		KeyURLLabel: "Get a Novita AI API key",
		KeyVariable: "NOVITA_API_KEY",
		CheckKey:    Bearer("https://api.novita.ai/openapi/v1/billing/balance/detail"),
		Models: []Model{
			{ID: "moonshotai/kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "zai-org/glm-5.3", Label: "GLM-5.3", ContextWindow: 1_048_576},
			{ID: "deepseek/deepseek-v4-pro-0813", Label: "DeepSeek V4 Pro", ContextWindow: 1_048_576},
		},
		Anthropic: &Anthropic{BaseURL: "https://api.novita.ai/anthropic", FastModel: "deepseek/deepseek-v4.1-flash"},
		Responses: &Responses{BaseURL: "https://api.novita.ai/openai/v1"},
	}
}

// huggingFace runs open models through Hugging Face's Inference Providers
// in Claude Code (https://huggingface.co/docs/inference-providers/integrations/claude-code).
// Its Responses API is in beta, so it offers no Codex harness. The token
// needs the "Make calls to Inference Providers" permission.
func huggingFace() Vendor {
	return Vendor{
		ID:          "huggingface",
		Label:       "Hugging Face",
		KeyLabel:    "Hugging Face access token",
		KeyURL:      "https://huggingface.co/settings/tokens",
		KeyURLLabel: "Get a Hugging Face access token",
		CheckKey:    Bearer("https://huggingface.co/api/whoami-v2"),
		Models: []Model{
			{ID: "moonshotai/Kimi-K3.1-Pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "zai-org/GLM-5.3", Label: "GLM-5.3", ContextWindow: 1_048_576},
		},
		Anthropic: &Anthropic{BaseURL: "https://router.huggingface.co", FastModel: "deepseek-ai/DeepSeek-V4.1-Flash"},
	}
}

// ollama runs open models on Ollama's cloud in Claude Code
// (https://docs.ollama.com/integrations/claude-code). Its Responses API
// takes no custom tools, which Codex edits files with, so it offers no
// Codex harness.
func ollama() Vendor {
	return Vendor{
		ID:          "ollama",
		Label:       "Ollama Cloud",
		KeyLabel:    "Ollama API key",
		KeyURL:      "https://ollama.com/settings/keys",
		KeyURLLabel: "Get an Ollama API key",
		CheckKey:    Bearer("https://ollama.com/api/balance"),
		Models: []Model{
			{ID: "kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_048_576, Images: true},
			{ID: "glm-5.3", Label: "GLM-5.3", ContextWindow: 1_048_576},
		},
		Anthropic: &Anthropic{BaseURL: "https://ollama.com", FastModel: "glm-5.3-flash"},
	}
}

// stepFun runs StepFun's models with a pay-as-you-go key
// (https://platform.stepfun.ai/docs/en/step-plan/integrations/claude-code,
// https://platform.stepfun.ai/docs/en/api-reference/responses/responses-create).
// It documents no endpoint to read with a key, so a key is checked with a
// message request it refuses.
func stepFun() Vendor {
	return Vendor{
		ID:          "stepfun",
		Label:       "StepFun",
		KeyLabel:    "StepFun API key",
		KeyURL:      "https://platform.stepfun.ai/interface-key",
		KeyURLLabel: "Get a StepFun API key",
		KeyVariable: "STEPFUN_API_KEY",
		CheckKey:    Messages("https://api.stepfun.ai", "step-3.7-flash"),
		Models: []Model{
			{ID: "step-5", Label: "Step 5", ContextWindow: 1_000_000, Images: true},
			{ID: "step-3.7-flash", Label: "Step 3.7 Flash", ContextWindow: 256_000, Images: true},
		},
		Anthropic: &Anthropic{BaseURL: "https://api.stepfun.ai", FastModel: "step-3.7-flash"},
		Responses: &Responses{BaseURL: "https://api.stepfun.ai/v1"},
	}
}

// miMo runs Xiaomi's MiMo models with a pay-as-you-go key
// (https://mimo.mi.com/docs/en-US/integration/claudecode.md,
// https://mimo.mi.com/docs/en-US/integration/codex-configuration.md).
func miMo() Vendor {
	return Vendor{
		ID:          "mimo",
		Label:       "Xiaomi MiMo",
		KeyLabel:    "Xiaomi MiMo API key",
		KeyURL:      "https://mimo.mi.com/platform/console/api-keys",
		KeyURLLabel: "Get a Xiaomi MiMo API key",
		KeyVariable: "MIMO_API_KEY",
		CheckKey:    Bearer("https://api.xiaomimimo.com/v1/models"),
		Models: []Model{
			{ID: "mimo-v2.6-pro", Label: "MiMo V2.6 Pro", ContextWindow: 1_000_000},
			{ID: "mimo-v2.6-pro-ultraspeed", Label: "MiMo V2.6 Pro Ultraspeed", ContextWindow: 1_000_000},
		},
		Anthropic: &Anthropic{BaseURL: "https://api.xiaomimimo.com/anthropic", FastModel: "mimo-v2.6-flash"},
		Responses: &Responses{BaseURL: "https://api.xiaomimimo.com/v1"},
	}
}

// longCat runs Meituan's LongCat model
// (https://longcat.chat/platform/docs/zh/claude-code,
// https://longcat.chat/platform/docs/zh/codex).
func longCat() Vendor {
	return Vendor{
		ID:          "longcat",
		Label:       "LongCat",
		KeyLabel:    "LongCat API key",
		KeyURL:      "https://longcat.chat/platform/api_keys",
		KeyURLLabel: "Get a LongCat API key",
		KeyVariable: "LONGCAT_API_KEY",
		CheckKey:    Bearer("https://api.longcat.chat/openai/v1/models"),
		Models:      []Model{{ID: "LongCat-2.5", ContextWindow: 1_000_000, Images: true}},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.longcat.chat/anthropic",
			FastModel: "LongCat-2.5",
			Env:       []string{"CLAUDE_CODE_MAX_OUTPUT_TOKENS=262144"},
		},
		Responses: &Responses{BaseURL: "https://api.longcat.chat/openai/v1"},
	}
}

// siliconFlow runs open models on SiliconFlow's international site in
// Claude Code (https://docs.siliconflow.com/en/usercases/use-siliconcloud-in-ClaudeCode.md);
// it has no Responses API.
func siliconFlow() Vendor {
	return Vendor{
		ID:          "siliconflow",
		Label:       "SiliconFlow",
		KeyLabel:    "SiliconFlow API key",
		KeyURL:      "https://cloud.siliconflow.com/account/ak",
		KeyURLLabel: "Get a SiliconFlow API key",
		CheckKey:    Bearer("https://api.siliconflow.com/v1/models"),
		Models:      []Model{{ID: "deepseek-ai/DeepSeek-V4-Pro-0813", Label: "DeepSeek V4 Pro", ContextWindow: 1_050_000}},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.siliconflow.com",
			FastModel: "deepseek-ai/DeepSeek-V4-Pro-0813",
			Env:       []string{"CLAUDE_CODE_DISABLE_EXPERIMENTAL_BETAS=1"},
		},
	}
}

// miniMaxChina runs MiniMax's models with a key from its China platform
// (https://platform.minimax.cn/docs/token-plan/claude-code.md,
// https://platform.minimax.cn/docs/api-reference/responses-create).
func miniMaxChina() Vendor {
	return Vendor{
		ID:          "minimax-cn",
		Label:       "MiniMax China",
		KeyLabel:    "MiniMax China API key",
		KeyURL:      "https://platform.minimax.cn/console/plan",
		KeyURLLabel: "Get a MiniMax China API key",
		KeyVariable: "MINIMAX_CN_API_KEY",
		CheckKey:    Bearer("https://api.minimax.cn/v1/models"),
		Models: []Model{
			{ID: "MiniMax-M4", ContextWindow: 1_000_000, Images: true},
			{ID: "MiniMax-M3", ContextWindow: 1_000_000},
			{ID: "MiniMax-M3.1-Flash", ContextWindow: 1_000_000},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.minimax.cn/anthropic",
			FastModel: "MiniMax-M3.1-Flash",
			Env:       []string{"CLAUDE_CODE_AUTO_COMPACT_WINDOW=524288", "CLAUDE_CODE_EFFORT_LEVEL=max"},
		},
		Responses: &Responses{BaseURL: "https://api.minimax.cn/v1"},
	}
}

// glmChina runs Zhipu's GLM models with a key from bigmodel.cn
// (https://docs.bigmodel.cn/cn/coding-plan/tool/claude,
// https://docs.bigmodel.cn/cn/coding-plan/tool/codex.md).
func glmChina() Vendor {
	return Vendor{
		ID:          "glm-cn",
		Label:       "GLM China",
		KeyLabel:    "Zhipu (bigmodel.cn) API key",
		KeyURL:      "https://bigmodel.cn/apikey/coding-plan-per",
		KeyURLLabel: "Get a Zhipu API key",
		KeyVariable: "ZHIPU_API_KEY",
		CheckKey:    Bearer("https://open.bigmodel.cn/api/paas/v4/models"),
		Models: []Model{
			{ID: "glm-5.4", Label: "GLM-5.4", ContextWindow: 1_000_000, Images: true},
			{ID: "glm-5.3", Label: "GLM-5.3", ContextWindow: 1_000_000},
			{ID: "glm-5.3-flash", Label: "GLM-5.3-Flash", ContextWindow: 1_000_000, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://open.bigmodel.cn/api/anthropic",
			FastModel: "glm-5.3-flash",
			Env:       []string{"API_TIMEOUT_MS=3000000", "CLAUDE_CODE_AUTO_COMPACT_WINDOW=512000"},
		},
		Responses:       &Responses{BaseURL: "https://open.bigmodel.cn/api/v1"},
		LimitResetGuide: glmResetCards(glmChinaResetCardsURL),
	}
}

// kimiChina runs Moonshot's Kimi models with a key from its China
// platform (https://platform.kimi.com/docs/guide/claude-code-kimi.md,
// https://platform.kimi.com/docs/api/responses.md).
func kimiChina() Vendor {
	return Vendor{
		ID:          "kimi-cn",
		Label:       "Kimi China",
		KeyLabel:    "Kimi China platform API key",
		KeyURL:      "https://platform.kimi.com/console/api-keys",
		KeyURLLabel: "Get a Kimi China platform API key",
		KeyVariable: "MOONSHOT_CN_API_KEY",
		CheckKey:    Bearer("https://api.moonshot.cn/v1/models"),
		Models: []Model{
			{ID: "kimi-k3.1-pro", Label: "Kimi K3.1 Pro", ContextWindow: 1_000_000, Images: true},
			{ID: "kimi-k3", Label: "Kimi K3", ContextWindow: 1_000_000, Images: true},
		},
		Anthropic: &Anthropic{
			BaseURL:   "https://api.moonshot.cn/anthropic",
			FastModel: "kimi-k3.1-pro-highspeed",
			Env:       []string{"CLAUDE_CODE_EFFORT_LEVEL=max"},
		},
		Responses: &Responses{BaseURL: "https://api.moonshot.cn/v1"},
	}
}
