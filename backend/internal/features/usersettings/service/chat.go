package service

import (
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
)

// defaultChat is the Chat every scope starts with.
func defaultChat() usersettings.Chat {
	return usersettings.Chat{
		Provider:        harnessservice.ProviderCodex,
		Mode:            usersettings.ChatModeDefault,
		ReasoningEffort: usersettings.ReasoningEffortAuto,
		ServiceTier:     usersettings.ServiceTierAuto,
		ApprovalPolicy:  usersettings.ApprovalPolicy(harnessservice.DefaultApprovalPolicy),
		SandboxPolicy:   usersettings.SandboxPolicy(harnessservice.DefaultSandboxPolicy),
	}
}
