package codex

import "errors"

var ErrCodexAPIKeyAuth = errors.New("Codex is logged in with an API key; run codex login with ChatGPT to use subscription limits")

var ErrCodexNotFound = errors.New("codex CLI not found on PATH - install it first")
