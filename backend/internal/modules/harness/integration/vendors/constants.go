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
