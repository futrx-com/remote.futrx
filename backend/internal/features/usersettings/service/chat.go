package service

import (
	"strings"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Chat is what a new chat starts with. Host chats and project chats each have
// their own.
type Chat struct {
	Provider        ChatProvider    `json:"provider"`
	AccountID       string          `json:"accountId"`
	Model           string          `json:"model"`
	Mode            ChatMode        `json:"mode"`
	ReasoningEffort ReasoningEffort `json:"reasoningEffort"`
	ServiceTier     ServiceTier     `json:"serviceTier"`
	ApprovalPolicy  ApprovalPolicy  `json:"approvalPolicy"`
	SandboxPolicy   SandboxPolicy   `json:"sandboxPolicy"`
}

// ChatUpdate is a partial change to Chat. A nil field is left as it is.
type ChatUpdate struct {
	Provider        *ChatProvider    `json:"provider,omitempty"`
	AccountID       *string          `json:"accountId,omitempty"`
	Model           *string          `json:"model,omitempty"`
	Mode            *ChatMode        `json:"mode,omitempty"`
	ReasoningEffort *ReasoningEffort `json:"reasoningEffort,omitempty"`
	ServiceTier     *ServiceTier     `json:"serviceTier,omitempty"`
	ApprovalPolicy  *ApprovalPolicy  `json:"approvalPolicy,omitempty"`
	SandboxPolicy   *SandboxPolicy   `json:"sandboxPolicy,omitempty"`
}

// ChatProvider is an installed harness provider, such as codex.
type ChatProvider = harness.ProviderID

// ChatMode is how a new chat starts: default or plan.
type ChatMode string

// ReasoningEffort is how hard the model reasons. Each provider defines its own
// values; empty lets the provider choose.
type ReasoningEffort string

// ServiceTier is the provider's speed or priority tier. Each provider defines
// its own values; empty lets the provider choose.
type ServiceTier string

// ApprovalPolicy is when the agent asks before acting: never, untrusted, or
// on-request.
type ApprovalPolicy string

// SandboxPolicy is what the agent may change: readOnly, workspaceWrite, or
// dangerFullAccess.
type SandboxPolicy string

// defaultChat is the Chat every scope starts with.
func defaultChat() Chat {
	return Chat{
		Provider:        harness.ProviderCodex,
		Mode:            usersettings.ChatModeDefault,
		ReasoningEffort: usersettings.ReasoningEffortAuto,
		ServiceTier:     usersettings.ServiceTierAuto,
		ApprovalPolicy:  ApprovalPolicy(configconstants.DefaultHarnessApprovalPolicy),
		SandboxPolicy:   SandboxPolicy(configconstants.DefaultHarnessSandboxPolicy),
	}
}

// repaired returns the chat with every value that is no longer allowed
// replaced by the one in defaults. The service checks the provider, because
// that depends on what is installed.
func (c Chat) repaired(defaults Chat) Chat {
	c = c.trimmed()
	if !c.Mode.valid() {
		c.Mode = defaults.Mode
	}
	if !c.ReasoningEffort.valid() {
		c.ReasoningEffort = defaults.ReasoningEffort
	}
	if !c.ServiceTier.valid() {
		c.ServiceTier = defaults.ServiceTier
	}
	if !c.ApprovalPolicy.valid() {
		c.ApprovalPolicy = defaults.ApprovalPolicy
	}
	if !c.SandboxPolicy.valid() {
		c.SandboxPolicy = defaults.SandboxPolicy
	}
	return c
}

// applied returns the chat with the fields present in update changed, or the
// error of the first one whose value is not allowed. The service checks the
// provider, because that depends on what is installed.
func (c Chat) applied(update ChatUpdate) (Chat, error) {
	if update.AccountID != nil {
		c.AccountID = *update.AccountID
	}
	if update.Model != nil {
		c.Model = *update.Model
	}
	if update.Mode != nil {
		c.Mode = *update.Mode
	}
	if update.ReasoningEffort != nil {
		c.ReasoningEffort = *update.ReasoningEffort
	}
	if update.ServiceTier != nil {
		c.ServiceTier = *update.ServiceTier
	}
	if update.ApprovalPolicy != nil {
		c.ApprovalPolicy = *update.ApprovalPolicy
	}
	if update.SandboxPolicy != nil {
		c.SandboxPolicy = *update.SandboxPolicy
	}
	c = c.trimmed()

	switch {
	case update.Mode != nil && !c.Mode.valid():
		return c, usersettings.ErrInvalidChatMode
	case update.ReasoningEffort != nil && !c.ReasoningEffort.valid():
		return c, usersettings.ErrInvalidReasoningEffort
	case update.ServiceTier != nil && !c.ServiceTier.valid():
		return c, usersettings.ErrInvalidServiceTier
	case update.ApprovalPolicy != nil && !c.ApprovalPolicy.valid():
		return c, usersettings.ErrInvalidApprovalPolicy
	case update.SandboxPolicy != nil && !c.SandboxPolicy.valid():
		return c, usersettings.ErrInvalidSandboxPolicy
	}
	return c, nil
}

// trimmed returns the chat without spaces around its values, and with the
// mode in lower case.
func (c Chat) trimmed() Chat {
	c.AccountID = strings.TrimSpace(c.AccountID)
	c.Model = strings.TrimSpace(c.Model)
	c.Mode = ChatMode(strings.ToLower(strings.TrimSpace(string(c.Mode))))
	c.ReasoningEffort = ReasoningEffort(strings.TrimSpace(string(c.ReasoningEffort)))
	c.ServiceTier = ServiceTier(strings.TrimSpace(string(c.ServiceTier)))
	c.ApprovalPolicy = ApprovalPolicy(strings.TrimSpace(string(c.ApprovalPolicy)))
	c.SandboxPolicy = SandboxPolicy(strings.TrimSpace(string(c.SandboxPolicy)))
	return c
}

// valid reports whether the mode is default or plan.
func (m ChatMode) valid() bool {
	return m == usersettings.ChatModeDefault || m == usersettings.ChatModePlan
}

// valid reports whether the effort is empty or made only of letters, digits,
// '-', '_', and '.', which is what every provider's values look like.
func (e ReasoningEffort) valid() bool { return harness.ValidPreferenceValue(string(e)) }

// valid reports whether the tier is empty or made only of letters, digits,
// '-', '_', and '.', which is what every provider's values look like.
func (t ServiceTier) valid() bool { return harness.ValidPreferenceValue(string(t)) }

// valid reports whether the policy is never, untrusted, or on-request.
func (p ApprovalPolicy) valid() bool { return harness.ValidApprovalPolicy(string(p)) }

// valid reports whether the policy is readOnly, workspaceWrite, or
// dangerFullAccess.
func (p SandboxPolicy) valid() bool { return harness.ValidSandboxPolicy(string(p)) }
