package service

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// withDefaultProvider attributes an event without a provider to provider.
func withDefaultProvider(ev harnessservice.Event, provider harnessservice.ProviderID) harnessservice.Event {
	if ev.Provider == "" {
		ev.Provider = provider
	}
	return ev
}

// chatEventFromAgentEvent maps a harness event to the chat event it is
// stored and streamed as, or reports false for an event the chat does not
// keep.
func chatEventFromAgentEvent(ev harnessservice.Event) (ChatEvent, bool) {
	t := ev.T
	if t == 0 {
		t = time.Now().UnixMilli()
	}

	out := ChatEvent{
		T:             t,
		Provider:      ev.Provider,
		AccountID:     ev.AccountID,
		Raw:           ev.Raw,
		Native:        ev.Native,
		InteractionID: ev.InteractionID,
		Status:        ev.Status,
	}
	switch ev.Type {
	case harnessservice.EventInputAccepted:
		out.Type = "provider_event"
		out.Name = string(harnessservice.EventInputAccepted)
	case harnessservice.EventSessionUpdated:
		out.Type = "session"
		out.Model = ev.Model
		out.SetSession(chat.Provider(ev.Provider), ev.SessionID)
	case harnessservice.EventSystem:
		out.Type = "system"
		out.Subtype = ev.Subtype
		if ev.Subtype == "background_task" {
			out.ID = ev.ItemID
		}
		out.Data = ev.Data
	case harnessservice.EventAssistantTextDelta:
		out.Type = "assistant_text"
		out.Text = ev.Text
		out.MessageID = agentEventMessageID(ev)
	case harnessservice.EventReasoningDelta:
		out.Type = "thinking"
		out.Text = ev.Text
		out.MessageID = agentEventMessageID(ev)
	case harnessservice.EventToolStarted:
		out.Type = "tool_use_start"
		out.ParentToolUseID = ev.ParentToolUseID
		out.ID = ev.ItemID
		out.Name = ev.ToolName
		out.Input = ev.Input
	case harnessservice.EventToolCompleted:
		out.Type = "tool_use_end"
		out.AgentID = ev.AgentID
		out.ID = ev.ItemID
		out.Output = ev.Output
		out.IsError = ev.IsError
	case harnessservice.EventInteractionRequest:
		out.Type = "interaction_request"
		out.ID = ev.InteractionID
		out.Name = ev.ToolName
		out.Input = ev.Input
	case harnessservice.EventInteractionDone:
		out.Type = "interaction_resolved"
		out.ID = ev.InteractionID
		out.Name = ev.ToolName
		out.Data = ev.Data
	case harnessservice.EventTurnStatus, harnessservice.EventRunInterrupted:
		out.Type = "turn_status"
		out.Usage = ev.Usage
		out.Provider = chat.Provider(ev.Provider)
		out.Data = ev.Data
		if ev.Type == harnessservice.EventRunInterrupted && out.Status == "" {
			out.Status = "interrupted"
		}
	case harnessservice.EventCollaboration:
		out.Type = "collaboration"
		out.ID = ev.ItemID
		out.Name = ev.ToolName
		out.Data = ev.Data
	case harnessservice.EventProviderNative:
		out.Type = "provider_event"
		if ev.Native != nil {
			out.Name = ev.Native.Method
		}
		out.Data = ev.Data
	case harnessservice.EventUsageUpdated:
		out.Type = "usage_update"
		out.Subtype, out.ID, out.Model = ev.Subtype, ev.ItemID, ev.Model
		out.ParentToolUseID = ev.ParentToolUseID
		if ev.Subtype == "subagent" {
			out.Type = "usage_component"
		}
		out.Usage = ev.Usage
	case harnessservice.EventRunCompleted:
		out.Type = "complete"
		out.NotificationSummary = ev.NotificationSummary
		// Persist the provider per turn. A chat can switch agents, so its current
		// metadata is not sufficient for an offline usage-ledger rebuild.
		out.Provider = chat.Provider(ev.Provider)
		out.Usage = ev.Usage
	case harnessservice.EventRunFailed, harnessservice.EventError:
		// A failure the provider already reported arrives without a message.
		if ev.Type == harnessservice.EventRunFailed && ev.Message == "" {
			if len(ev.Usage) == 0 {
				return ChatEvent{}, false
			}
			out.Type, out.Status, out.Usage = "turn_status", "failed", ev.Usage
			break
		}
		out.Usage = ev.Usage
		out.Type = "error"
		out.Message = ev.Message
	default:
		return ChatEvent{}, false
	}
	return out, true
}

// agentEventMessageID is the message a text delta belongs to.
func agentEventMessageID(event harnessservice.Event) string {
	if event.MessageID != "" {
		return event.MessageID
	}
	return event.ItemID
}
