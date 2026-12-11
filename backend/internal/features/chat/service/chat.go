package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// ID names a chat: 4 to 32 lowercase hexadecimal characters.
type ID string

// ProjectID names the project a chat belongs to; empty outside a project.
type ProjectID string

// Provider is the agent a chat runs, as the harness names it.
type Provider = harness.ProviderID

// SessionIDs maps each agent to its native session in a chat.
type SessionIDs map[Provider]string

// Meta is a chat: its title, agent and settings, project, native sessions,
// and when it was created, last written, and last read.
type Meta struct {
	ID                   ID         `json:"id"`
	Title                string     `json:"title"`
	Provider             Provider   `json:"provider,omitempty"`
	AccountID            string     `json:"accountId,omitempty"`
	Sessions             SessionIDs `json:"sessions,omitempty"`
	ClaudeSessionID      string     `json:"claudeSessionId,omitempty"`
	CodexSessionID       string     `json:"codexSessionId,omitempty"`
	KimiSessionID        string     `json:"kimiSessionId,omitempty"`
	AntigravitySessionID string     `json:"antigravitySessionId,omitempty"`
	Cwd                  string     `json:"cwd,omitempty"`
	CreatedAt            int64      `json:"createdAt"`
	LastMessageAt        int64      `json:"lastMessageAt"`
	LastReadAt           int64      `json:"lastReadAt,omitempty"`
	Running              bool       `json:"running,omitempty"`
	Model                string     `json:"model"`
	Mode                 string     `json:"mode"`
	ReasoningEffort      string     `json:"reasoningEffort"`
	ServiceTier          string     `json:"serviceTier"`
	ApprovalPolicy       string     `json:"approvalPolicy"`
	SandboxPolicy        string     `json:"sandboxPolicy"`
	ProjectID            ProjectID  `json:"projectId,omitempty"`
	ForkPending          bool       `json:"forkPending,omitempty"`
	SelectedSkills       []SkillRef `json:"selectedSkills,omitempty"`
	SetupRepair          bool       `json:"setupRepair,omitempty"`
}

// SkillRef is a skill selected for a chat's prompts.
type SkillRef struct {
	Name     string   `json:"name"`
	Command  string   `json:"command,omitempty"`
	Provider Provider `json:"provider,omitempty"`
	Source   string   `json:"source,omitempty"`
}

// HandoffCompaction names the agents a handoff compacted history between.
type HandoffCompaction struct {
	From Provider `json:"from"`
	To   Provider `json:"to"`
}

// Event is one entry in a chat's event log, as stored and as sent to the
// browser.
type Event struct {
	Seq    int64  `json:"seq,omitempty"`
	T      int64  `json:"t"`
	Type   string `json:"type"`
	TurnID string `json:"turnId,omitempty"`
	// UserEmail snapshots the authenticated Remote account that initiated the
	// run. It stays with history even if the account is later removed.
	UserEmail            string          `json:"userEmail,omitempty"`
	Text                 string          `json:"text,omitempty"`
	MessageID            string          `json:"messageId,omitempty"`
	ID                   string          `json:"id,omitempty"`
	Name                 string          `json:"name,omitempty"`
	Input                json.RawMessage `json:"input,omitempty"`
	Output               string          `json:"output,omitempty"`
	OutputRef            string          `json:"outputRef,omitempty"`
	OutputBytes          int64           `json:"outputBytes,omitempty"`
	OutputTruncated      bool            `json:"outputTruncated,omitempty"`
	IsError              bool            `json:"isError,omitempty"`
	ToolName             string          `json:"toolName,omitempty"`
	Subtype              string          `json:"subtype,omitempty"`
	Data                 json.RawMessage `json:"data,omitempty"`
	SessionID            string          `json:"sessionId,omitempty"`
	ClaudeSessionID      string          `json:"claudeSessionId,omitempty"`
	CodexSessionID       string          `json:"codexSessionId,omitempty"`
	KimiSessionID        string          `json:"kimiSessionId,omitempty"`
	AntigravitySessionID string          `json:"antigravitySessionId,omitempty"`
	Provider             Provider        `json:"provider,omitempty"`
	Model                string          `json:"model,omitempty"`
	AccountID            string          `json:"accountId,omitempty"`
	Raw                  json.RawMessage `json:"raw,omitempty"`
	Usage                json.RawMessage `json:"usage,omitempty"`
	Message              string          `json:"message,omitempty"`
	// NotificationSummary is transient notification metadata. It is neither
	// written to the event log nor exposed in the chat event wire format.
	NotificationSummary string             `json:"-"`
	Running             bool               `json:"running,omitempty"`
	Handoff             *HandoffCompaction `json:"handoff,omitempty"`
	HistoryVersion      string             `json:"historyVersion,omitempty"`
	// ScheduledTaskID marks events produced by a scheduled run rather than an
	// interactive one, so consumers can tell "your turn finished" from "a task
	// ran while you were away".
	ApplicationID        string                  `json:"applicationId,omitempty"`
	ApplicationRequestID string                  `json:"applicationRequestId,omitempty"`
	ScheduledTaskID      string                  `json:"scheduledTaskId,omitempty"`
	Native               *harness.NativeEnvelope `json:"native,omitempty"`
	InteractionID        string                  `json:"interactionId,omitempty"`
	Status               string                  `json:"status,omitempty"`
}

// EventPageQuery selects a page of events: at most Limit, before BeforeSeq
// when it is positive.
type EventPageQuery struct {
	Limit     int
	BeforeSeq int64
}

// EventPage is a page of events, oldest first, and where the next older
// page starts.
type EventPage struct {
	Events     []Event `json:"events"`
	NextBefore int64   `json:"nextBefore,omitempty"`
	LastSeq    int64   `json:"lastSeq"`
	HasMore    bool    `json:"hasMore"`
}

// CreateInput is what a new chat may set.
type CreateInput struct {
	Title           string     `json:"title,omitempty"`
	Cwd             string     `json:"cwd,omitempty"`
	Provider        Provider   `json:"provider,omitempty"`
	AccountID       string     `json:"accountId,omitempty"`
	Model           string     `json:"model,omitempty"`
	Mode            string     `json:"mode,omitempty"`
	ReasoningEffort string     `json:"reasoningEffort,omitempty"`
	ServiceTier     string     `json:"serviceTier,omitempty"`
	ApprovalPolicy  string     `json:"approvalPolicy,omitempty"`
	SandboxPolicy   string     `json:"sandboxPolicy,omitempty"`
	ProjectID       ProjectID  `json:"projectId,omitempty"`
	SelectedSkills  []SkillRef `json:"selectedSkills,omitempty"`
}

// UpdateInput is what an update changes: every field that is not nil.
type UpdateInput struct {
	Title           *string     `json:"title,omitempty"`
	Cwd             *string     `json:"cwd,omitempty"`
	Provider        *Provider   `json:"provider,omitempty"`
	AccountID       *string     `json:"accountId,omitempty"`
	Model           *string     `json:"model,omitempty"`
	Mode            *string     `json:"mode,omitempty"`
	ReasoningEffort *string     `json:"reasoningEffort,omitempty"`
	ServiceTier     *string     `json:"serviceTier,omitempty"`
	ApprovalPolicy  *string     `json:"approvalPolicy,omitempty"`
	SandboxPolicy   *string     `json:"sandboxPolicy,omitempty"`
	SelectedSkills  *[]SkillRef `json:"selectedSkills,omitempty"`
}

// NormalizeSessions makes the provider-keyed session map authoritative while
// preserving the four legacy JSON fields during the compatibility window.
// Legacy records are imported when no generic value exists.
func (m *Meta) NormalizeSessions() {
	if m == nil {
		return
	}
	sessions := cloneSessions(m.Sessions)
	for provider, legacy := range map[Provider]string{
		chat.ProviderClaude:      m.ClaudeSessionID,
		chat.ProviderCodex:       m.CodexSessionID,
		chat.ProviderKimi:        m.KimiSessionID,
		chat.ProviderAntigravity: m.AntigravitySessionID,
	} {
		if _, exists := sessions[provider]; !exists && strings.TrimSpace(legacy) != "" {
			if sessions == nil {
				sessions = make(SessionIDs)
			}
			sessions[provider] = legacy
		}
	}
	for provider, sessionID := range sessions {
		sessionID = strings.TrimSpace(sessionID)
		if sessionID == "" {
			delete(sessions, provider)
			continue
		}
		sessions[provider] = sessionID
	}
	if len(sessions) == 0 {
		sessions = nil
	}
	m.Sessions = sessions
	m.syncLegacySessions()
}

// SessionID returns the chat's native session with provider, from the
// generic map or else the legacy field.
func (m Meta) SessionID(provider Provider) string {
	if sessionID := strings.TrimSpace(m.Sessions[provider]); sessionID != "" {
		return sessionID
	}
	switch provider {
	case chat.ProviderClaude:
		return m.ClaudeSessionID
	case chat.ProviderCodex:
		return m.CodexSessionID
	case chat.ProviderKimi:
		return m.KimiSessionID
	case chat.ProviderAntigravity:
		return m.AntigravitySessionID
	default:
		return ""
	}
}

// SetSessionID records the chat's native session with provider; an empty
// sessionID forgets it.
func (m *Meta) SetSessionID(provider Provider, sessionID string) {
	if m == nil || provider == "" {
		return
	}
	m.NormalizeSessions()
	if m.Sessions == nil && strings.TrimSpace(sessionID) != "" {
		m.Sessions = make(SessionIDs)
	}
	if sessionID = strings.TrimSpace(sessionID); sessionID == "" {
		delete(m.Sessions, provider)
	} else {
		m.Sessions[provider] = sessionID
	}
	if len(m.Sessions) == 0 {
		m.Sessions = nil
	}
	m.syncLegacySessions()
}

// ClearSessionIDs forgets every native session of the chat.
func (m *Meta) ClearSessionIDs() {
	if m == nil {
		return
	}
	m.Sessions = nil
	m.ClaudeSessionID = ""
	m.CodexSessionID = ""
	m.KimiSessionID = ""
	m.AntigravitySessionID = ""
}

// SessionSnapshot returns a copy of the chat's normalized native sessions.
func (m Meta) SessionSnapshot() SessionIDs {
	m.NormalizeSessions()
	return cloneSessions(m.Sessions)
}

// syncLegacySessions mirrors the generic sessions to the legacy fields.
func (m *Meta) syncLegacySessions() {
	m.ClaudeSessionID = m.Sessions[chat.ProviderClaude]
	m.CodexSessionID = m.Sessions[chat.ProviderCodex]
	m.KimiSessionID = m.Sessions[chat.ProviderKimi]
	m.AntigravitySessionID = m.Sessions[chat.ProviderAntigravity]
}

// SetSession records a generic session event and mirrors known provider IDs to
// the legacy event fields consumed by older frontend builds.
func (e *Event) SetSession(provider Provider, sessionID string) {
	if e == nil {
		return
	}
	e.Provider = provider
	e.SessionID = strings.TrimSpace(sessionID)
	e.ClaudeSessionID = ""
	e.CodexSessionID = ""
	e.KimiSessionID = ""
	e.AntigravitySessionID = ""
	switch provider {
	case chat.ProviderClaude:
		e.ClaudeSessionID = e.SessionID
	case chat.ProviderCodex:
		e.CodexSessionID = e.SessionID
	case chat.ProviderKimi:
		e.KimiSessionID = e.SessionID
	case chat.ProviderAntigravity:
		e.AntigravitySessionID = e.SessionID
	}
}

// NormalizeSession imports legacy event fields and then mirrors the generic
// provider/session pair back to those fields for old clients.
func (e *Event) NormalizeSession() {
	if e == nil {
		return
	}
	provider := e.Provider
	sessionID := strings.TrimSpace(e.SessionID)
	if sessionID == "" {
		legacy := []struct {
			provider  Provider
			sessionID string
		}{
			{chat.ProviderClaude, e.ClaudeSessionID},
			{chat.ProviderCodex, e.CodexSessionID},
			{chat.ProviderKimi, e.KimiSessionID},
			{chat.ProviderAntigravity, e.AntigravitySessionID},
		}
		for _, candidate := range legacy {
			if provider != "" && candidate.provider != provider {
				continue
			}
			if strings.TrimSpace(candidate.sessionID) != "" {
				provider = candidate.provider
				sessionID = candidate.sessionID
				break
			}
		}
	}
	e.SetSession(provider, sessionID)
}

// cloneSessions copies sessions; empty becomes nil.
func cloneSessions(sessions SessionIDs) SessionIDs {
	if len(sessions) == 0 {
		return nil
	}
	cloned := make(SessionIDs, len(sessions))
	for provider, sessionID := range sessions {
		cloned[provider] = sessionID
	}
	return cloned
}

// NormalizeProvider returns the harness's name for provider, or Codex when it
// names no valid provider.
func NormalizeProvider(provider Provider) Provider {
	normalized := harness.NormalizeProviderID(string(provider))
	if normalized == "" || !harness.ValidProviderID(normalized) {
		return chat.ProviderCodex
	}
	return normalized
}

// NormalizeReasoningEffort normalizes a reasoning effort the way the harness
// normalizes preferences.
func NormalizeReasoningEffort(effort string) string {
	return harness.NormalizePreferenceValue(effort)
}

// NormalizeServiceTier keeps future provider tiers usable without requiring a
// frontend/backend release for every catalog addition. "" means Auto.
func NormalizeServiceTier(tier string) string {
	return harness.NormalizePreferenceValue(tier)
}

// NormalizeApprovalPolicy returns the harness's name for policy.
func NormalizeApprovalPolicy(policy string) string {
	return harness.NormalizeApprovalPolicy(policy)
}

// NormalizeSandboxPolicy returns the harness's name for policy.
func NormalizeSandboxPolicy(policy string) string {
	return harness.NormalizeSandboxPolicy(policy)
}

// NormalizeSelectedSkills trims skills, fills a missing name or command from
// the other and a missing provider from fallbackProvider, and drops empty and
// repeated skills; none becomes nil.
func NormalizeSelectedSkills(skills []SkillRef, fallbackProvider Provider) []SkillRef {
	fallbackProvider = NormalizeProvider(fallbackProvider)
	seen := map[string]bool{}
	normalized := make([]SkillRef, 0, len(skills))
	for _, skill := range skills {
		name := strings.TrimSpace(skill.Name)
		command := strings.TrimSpace(skill.Command)
		source := strings.TrimSpace(skill.Source)
		if command == "" {
			command = name
		}
		if name == "" {
			name = command
		}
		if name == "" || command == "" {
			continue
		}

		provider := skill.Provider
		if provider == "" {
			provider = fallbackProvider
		} else {
			provider = NormalizeProvider(provider)
		}
		key := strings.ToLower(string(provider)) + "\x00" + strings.ToLower(source) + "\x00" + strings.ToLower(command)
		if seen[key] {
			continue
		}
		seen[key] = true
		normalized = append(normalized, SkillRef{
			Name:     name,
			Command:  command,
			Provider: provider,
			Source:   source,
		})
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

// ValidID reports whether id is 4 to 32 lowercase hexadecimal characters.
func ValidID(id ID) bool {
	if len(id) < 4 || len(id) > 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// StagedContextDelivery is the delivery method the harness records for a
// handoff that staged the giver's context. The store compares recorded runs
// with it; storage may not import the harness, so it reads it here.
func StagedContextDelivery() string {
	return harness.StagedContextDelivery
}

// UnverifiedSessionError is the harness's error for a saved conversation the
// run's account cannot be shown to own. The store returns it when it cannot
// resume an imported session; storage may not import the harness, so it
// reads it here.
func UnverifiedSessionError() error {
	return harness.ErrUnverifiedSession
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
