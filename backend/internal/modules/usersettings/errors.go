package usersettings

import "errors"

var (
	ErrNotFound               = errors.New("user settings not found")
	ErrInvalidIdentity        = errors.New("user settings identity is required")
	ErrInvalidTheme           = errors.New("invalid appearance theme")
	ErrInvalidProject         = errors.New("invalid project ID")
	ErrInvalidChatProvider    = errors.New("invalid chat provider")
	ErrInvalidChatMode        = errors.New("invalid chat mode")
	ErrInvalidReasoningEffort = errors.New("invalid reasoning effort")
	ErrInvalidServiceTier     = errors.New("invalid service tier")
	ErrInvalidApprovalPolicy  = errors.New("invalid approval policy")
	ErrInvalidSandboxPolicy   = errors.New("invalid sandbox policy")
)
