package mcp

import "errors"

// ErrMissingSecret means a secret setting has no value in the secret store.
var ErrMissingSecret = errors.New("MCP server secret is not set")

// ErrUnknownServer means no server of that name is stored for the owner.
var ErrUnknownServer = errors.New("unknown MCP server")
