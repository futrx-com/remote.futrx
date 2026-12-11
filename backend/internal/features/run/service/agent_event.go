package service

import (
	"time"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// withDefaultProvider attributes an event without a provider to provider.
func withDefaultProvider(ev harness.Event, provider harness.ProviderID) harness.Event {
	if ev.Provider == "" {
		ev.Provider = provider
	}
	return ev
}

// chatEventFromAgentEvent maps a harness event to the chat event it is
// stored and streamed as, or reports false for an event the chat does not
// keep.
func chatEventFromAgentEvent(ev harness.Event) (ChatEvent, bool) {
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
	case harness.EventInputAccepted:
		out.Type = "provider_event"
		out.Name = string(harness.EventInputAccepted)
	case harness.EventSessionUpdated:
		out.Type = "session"
		out.SetSession(chatservice.Provider(ev.Provider), ev.SessionID)
	case harness.EventSystem:
		out.Type = "system"
		out.Subtype = ev.Subtype
		out.Data = ev.Data
	case harness.EventAssistantTextDelta:
		out.Type = "assistant_text"
		out.Text = ev.Text
		out.MessageID = agentEventMessageID(ev)
	case harness.EventReasoningDelta:
		out.Type = "thinking"
		out.Text = ev.Text
		out.MessageID = agentEventMessageID(ev)
	case harness.EventToolStarted:
		out.Type = "tool_use_start"
		out.ID = ev.ItemID
		out.Name = ev.ToolName
		out.Input = ev.Input
	case harness.EventToolCompleted:
		out.Type = "tool_use_end"
		out.ID = ev.ItemID
		out.Output = ev.Output
		out.IsError = ev.IsError
	case harness.EventInteractionRequest:
		out.Type = "interaction_request"
		out.ID = ev.InteractionID
		out.Name = ev.ToolName
		out.Input = ev.Input
	case harness.EventInteractionDone:
		out.Type = "interaction_resolved"
		out.ID = ev.InteractionID
		out.Name = ev.ToolName
		out.Data = ev.Data
	case harness.EventTurnStatus, harness.EventRunInterrupted:
		out.Type = "turn_status"
		out.Provider = chatservice.Provider(ev.Provider)
		out.Data = ev.Data
		if ev.Type == harness.EventRunInterrupted && out.Status == "" {
			out.Status = "interrupted"
		}
	case harness.EventCollaboration:
		out.Type = "collaboration"
		out.ID = ev.ItemID
		out.Name = ev.ToolName
		out.Data = ev.Data
	case harness.EventProviderNative:
		out.Type = "provider_event"
		if ev.Native != nil {
			out.Name = ev.Native.Method
		}
		out.Data = ev.Data
	case harness.EventUsageUpdated:
		out.Type = "usage_update"
		out.Usage = ev.Usage
	case harness.EventRunCompleted:
		out.Type = "complete"
		out.NotificationSummary = ev.NotificationSummary
		// Persist the provider per turn. A chat can switch agents, so its current
		// metadata is not sufficient for an offline usage-ledger rebuild.
		out.Provider = chatservice.Provider(ev.Provider)
		out.Usage = ev.Usage
	case harness.EventRunFailed, harness.EventError:
		out.Type = "error"
		out.Message = ev.Message
	default:
		return ChatEvent{}, false
	}
	return out, true
}

// agentEventMessageID is the message a text delta belongs to.
func agentEventMessageID(event harness.Event) string {
	if event.MessageID != "" {
		return event.MessageID
	}
	return event.ItemID
}
