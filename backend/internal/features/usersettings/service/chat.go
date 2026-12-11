package service

import (
	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// defaultChat is the Chat every scope starts with.
func defaultChat() usersettings.Chat {
	return usersettings.Chat{
		Provider:        harness.ProviderCodex,
		Mode:            usersettings.ChatModeDefault,
		ReasoningEffort: usersettings.ReasoningEffortAuto,
		ServiceTier:     usersettings.ServiceTierAuto,
		ApprovalPolicy:  usersettings.ApprovalPolicy(configconstants.DefaultHarnessApprovalPolicy),
		SandboxPolicy:   usersettings.SandboxPolicy(configconstants.DefaultHarnessSandboxPolicy),
	}
}
