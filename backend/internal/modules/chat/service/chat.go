package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
)

// CreateInput is what a new chat may set.
type CreateInput struct {
	// Private fields are assigned by the server, never by HTTP callers.
	PrivateID             chat.ID `json:"-"`
	PrivateOwner          string  `json:"-"`
	ApplicationInstanceID string  `json:"-"`

	Title           string          `json:"title,omitempty"`
	Cwd             string          `json:"cwd,omitempty"`
	Provider        chat.Provider   `json:"provider,omitempty"`
	AccountID       string          `json:"accountId,omitempty"`
	Model           string          `json:"model,omitempty"`
	Mode            string          `json:"mode,omitempty"`
	ReasoningEffort string          `json:"reasoningEffort,omitempty"`
	ServiceTier     string          `json:"serviceTier,omitempty"`
	ApprovalPolicy  string          `json:"approvalPolicy,omitempty"`
	SandboxPolicy   string          `json:"sandboxPolicy,omitempty"`
	ProjectID       chat.ProjectID  `json:"projectId,omitempty"`
	SelectedSkills  []chat.SkillRef `json:"selectedSkills,omitempty"`
}

// UpdateInput is what an update changes: every field that is not nil.
type UpdateInput struct {
	Title           *string          `json:"title,omitempty"`
	Cwd             *string          `json:"cwd,omitempty"`
	Provider        *chat.Provider   `json:"provider,omitempty"`
	AccountID       *string          `json:"accountId,omitempty"`
	Model           *string          `json:"model,omitempty"`
	Mode            *string          `json:"mode,omitempty"`
	ReasoningEffort *string          `json:"reasoningEffort,omitempty"`
	ServiceTier     *string          `json:"serviceTier,omitempty"`
	ApprovalPolicy  *string          `json:"approvalPolicy,omitempty"`
	SandboxPolicy   *string          `json:"sandboxPolicy,omitempty"`
	SelectedSkills  *[]chat.SkillRef `json:"selectedSkills,omitempty"`
}

// TitleFromPrompt produces a short summary used when a chat is created with
// no explicit title. First 60 chars of the first prompt, single line.
func TitleFromPrompt(prompt string) string {
	t := strings.TrimSpace(prompt)
	t = strings.ReplaceAll(t, "\n", " ")
	t = strings.ReplaceAll(t, "\r", " ")
	for strings.Contains(t, "  ") {
		t = strings.ReplaceAll(t, "  ", " ")
	}
	if len(t) > 60 {
		t = t[:60] + "..."
	}
	if t == "" {
		t = fmt.Sprintf("Chat %s", time.Now().Format("Jan 2 15:04"))
	}
	return t
}
