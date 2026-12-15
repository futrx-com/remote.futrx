package auth

import (
	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"time"
)

// originalHome retains the initial account's native conversation directory.
const originalHome = "original"

// accessCheckInterval bounds polling while a chat is active. A committed
// replacement wakes all active chats immediately.
const accessCheckInterval = 20 * time.Second

// minAccessLifetime keeps access-only copies outside CLI renewal windows.
const minAccessLifetime = 5 * time.Minute

// accountValidationTimeout bounds provider validation of a credential that
// no request context covers, such as the result of a finished login.
const accountValidationTimeout = 30 * time.Second

// accountErrorLimit bounds provider error text copied into login state.
const accountErrorLimit = 300

const (
	FlowCode     Flow = "code"
	FlowDevice   Flow = "device"
	FlowAPIKey   Flow = "api-key"
	FlowExternal Flow = "external"
)

const (
	codeSubscriptionBuffer = 8
	defaultCodeOutputLimit = 500
	// codeOutputDrainWait bounds how long completion waits for the PTY
	// reader to collect the final output after the command exits. A
	// descendant still holding the terminal open must not stall completion.
	codeOutputDrainWait = time.Second
)

const (
	subscriptionBuffer = 8
	// deviceOutputKeep bounds the raw login output retained for the
	// completion resolver.
	deviceOutputKeep = 4096
)

// completionOutputLimit bounds the CLI output handed to completion resolvers.
// It is long enough to carry the CLI's final status line into an error
// message without echoing its whole banner.
const completionOutputLimit = 300

const PermissionAccountUse rbac.Key = "agents.account.use"

const PermissionAccountsManage rbac.Key = "agents.accounts.manage"
