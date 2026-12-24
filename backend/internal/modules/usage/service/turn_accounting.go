package service

import "github.com/futrx-com/remote.futrx.com/internal/modules/chat"

// TurnAccounting folds a turn's events identically during live execution and
// replay. Providers repeat snapshots, including at the terminal event.
// Retain one latest reading per source and keep no prompt or response text.
type TurnAccounting struct {
	main     chat.Event
	parts    []chat.Event
	children map[string]int
}

// Observe incorporates one event. The caller supplies events from one turn.
func (a *TurnAccounting) Observe(e chat.Event) {
	m := &a.main
	switch e.Type {
	case "user":
		*m = chat.Event{TurnID: e.TurnID, Provider: e.Provider, Model: e.Model, AccountID: e.AccountID,
			ServiceTier: e.ServiceTier, ReasoningEffort: e.ReasoningEffort, UserEmail: e.UserEmail,
			ApplicationID: e.ApplicationID, ApplicationRequestID: e.ApplicationRequestID}
		return
	case "usage_update":
		if len(e.Usage) > 0 {
			m.Usage = e.Usage
		}
		return
	case "usage_component":
		if e.ID == "" {
			return
		}
		switch e.Subtype {
		case "retry":
			if len(e.Usage) == 0 {
				e.Usage = m.Usage
			}
			m.Usage = nil
			m.Type, m.Status = "", ""
		case "compaction", "subagent":
		default:
			return
		}
		if e.Subtype == "subagent" {
			e.ID = m.TurnID + "/subagent/" + e.ID
			if a.children == nil {
				a.children = map[string]int{}
			}
			if i, ok := a.children[e.ID]; ok {
				a.parts[i] = e
				return
			}
			a.children[e.ID] = len(a.parts)
		}
		a.parts = append(a.parts, e)
		return
	case "complete":
		if e.Status != "failed" {
			e.Status = "succeeded"
		}
	case "turn_status":
		if e.Status != "failed" && e.Status != "interrupted" {
			return
		}
	case "error":
		if e.Status == "retrying" || m.Type == "complete" || m.Status == "interrupted" {
			return
		}
		e.Status = "failed"
	default:
		return
	}
	if e.Provider != "" {
		m.Provider = e.Provider
	}
	if e.AccountID != "" {
		m.AccountID = e.AccountID
	}
	if e.Model != "" {
		m.Model = e.Model
	}
	if e.UserEmail != "" {
		m.UserEmail = e.UserEmail
	}
	if e.ApplicationID != "" {
		m.ApplicationID, m.ApplicationRequestID = e.ApplicationID, e.ApplicationRequestID
	}
	if len(e.Usage) > 0 {
		m.Usage = e.Usage
	}
	m.Type, m.TurnID, m.T, m.Seq, m.Status, m.ScheduledTaskID = e.Type, e.TurnID, e.T, e.Seq, e.Status, e.ScheduledTaskID
}

// Ended indicates whether this turn already has a terminal event.
func (a *TurnAccounting) Ended() bool { return a.main.Type != "" }

// Entries returns independent rows. The primary row has the turn ID, and
// related rows carry their own ID and a reference to that same turn.
func (a *TurnAccounting) Entries() []RunEvent {
	entries := make([]RunEvent, 0, len(a.parts)+1)
	m := a.main
	for _, e := range a.parts {
		r := RunEvent{At: e.T, RunID: e.ID, ParentRunID: m.TurnID, Kind: e.Subtype, Status: e.Status,
			Provider: string(e.Provider), Model: e.Model, AccountID: e.AccountID, Usage: e.Usage}
		if e.Subtype == "retry" {
			r.Provider, r.Model, r.AccountID = string(m.Provider), m.Model, m.AccountID
			r.ReasoningEffort, r.ServiceTier = m.ReasoningEffort, m.ServiceTier
		}
		entries = append(entries, r)
	}
	if a.Ended() {
		entries = append(entries, RunEvent{At: m.T, RunID: m.TurnID, Kind: "prompt", Status: m.Status,
			Provider: string(m.Provider), Model: m.Model, AccountID: m.AccountID, Usage: m.Usage,
			ReasoningEffort: m.ReasoningEffort, ServiceTier: m.ServiceTier})
	}
	for i := range entries {
		entries[i].Scheduled = m.ScheduledTaskID != "" && m.ApplicationID == ""
		entries[i].UserEmail = m.UserEmail
		entries[i].ApplicationID = m.ApplicationID
		entries[i].ApplicationRequestID = m.ApplicationRequestID
	}
	return entries
}
