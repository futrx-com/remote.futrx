package vendors

import "time"

// A key check is one request to the vendor, given timeout, whose reply is
// read up to maxReplyBytes.
const (
	timeout       = 10 * time.Second
	maxReplyBytes = 64 << 10
)

// A Messages check posts to messagesPath under the vendor's endpoint, with
// the Anthropic API version Claude Code sends in anthropicVersionHeader.
const (
	messagesPath           = "/v1/messages"
	anthropicVersionHeader = "anthropic-version"
	anthropicVersion       = "2023-06-01"
)

// MiniMax's Token Plan: the prefix of its keys, the endpoint that reports
// a key's remaining limits, and the most of that reply read.
const (
	tokenPlanKeyPrefix  = "sk-cp-"
	miniMaxTokenPlanURL = "https://api.minimax.io/v1/token_plan/remains"
	maxTokenPlanBytes   = 1 << 20
)

// ZCode's pages on using a GLM Coding Plan's reset cards, in English and in
// Chinese.
const (
	glmResetCardsURL      = "https://zcode.z.ai/en/docs/usage-stats"
	glmChinaResetCardsURL = "https://zcode.z.ai/cn/docs/usage-stats"
)

// A model list is read in pages of modelListPageSize models, at most
// maxModelListPages of them, each reply up to maxModelListBytes, and keeps
// the newest releasesPerFamily versions of each model family: the newest
// for the default and the one before for organizations that cannot use the
// newest yet.
const (
	modelListPageSize = 1000
	maxModelListPages = 10
	maxModelListBytes = 8 << 20
	releasesPerFamily = 2
)

// OpenRouter's model list starts each Anthropic model's name with
// openRouterLabelPrefix and names image input imageModality.
const (
	openRouterLabelPrefix = "Anthropic: "
	imageModality         = "image"
)
