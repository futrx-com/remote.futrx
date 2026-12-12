package vendorkey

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
