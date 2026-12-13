package service

import (
	"context"
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// runEventRelay keeps a provider run's private notification trailer out of
// persisted chat events while forwarding visible text and accounting events.
// The trailer is stripped from assistant text and from the subagent messages
// collaboration events carry. It attributes events to the selected provider
// once, before any consumer sees them.
type runEventRelay struct {
	store         chatservice.Repository
	meter         meter
	ctx           context.Context
	chatID        chat.ID
	providerID    harnessservice.ProviderID
	ledger        ledgerRun
	emit          func(ChatEvent)
	notification  notificationSummaryFilter
	terminalSeen  bool
	lastMessageID string
}

// forward strips the trailer from ev, then stores, streams, and accounts it.
func (r *runEventRelay) forward(ev harnessservice.Event) {
	ev = withDefaultProvider(ev, r.providerID)
	if ev.Type == harnessservice.EventAssistantTextDelta {
		r.lastMessageID = agentEventMessageID(ev)
		ev.Text = r.notification.text(ev.Text)
		if ev.Text == "" {
			return
		}
	}
	if ev.Type == harnessservice.EventCollaboration {
		ev.Data = stripSubagentNotificationSummaries(ev.Data)
	}
	if ev.Type == harnessservice.EventRunCompleted || ev.Type == harnessservice.EventRunFailed || ev.Type == harnessservice.EventError {
		r.terminalSeen = true
		visible, summary := r.notification.finish()
		if visible != "" {
			r.emitAgentEvent(harnessservice.Event{
				T: ev.T, Type: harnessservice.EventAssistantTextDelta, Text: visible,
				Provider: ev.Provider, MessageID: r.lastMessageID,
			}, r.emit)
		}
		if ev.Type == harnessservice.EventRunCompleted {
			ev.NotificationSummary = summary
		}
	}
	r.emitAgentEvent(ev, r.emit)
	r.meter.recordRunUsage(r.ctx, r.ledger, ev)
	r.meter.recordQuota(r.ctx, ev)
}

// finish emits visible text still held back when the run ended without a
// terminal event.
func (r *runEventRelay) finish() {
	if r.terminalSeen {
		return
	}
	visible, _ := r.notification.finish()
	if visible != "" {
		r.emitAgentEvent(harnessservice.Event{
			Type: harnessservice.EventAssistantTextDelta, Text: visible,
			Provider: r.providerID, MessageID: r.lastMessageID,
		}, r.emit)
	}
}

// emitAgentEvent remembers a session the agent reports on the chat, then
// emits the chat event the agent event maps to, if any.
func (r *runEventRelay) emitAgentEvent(ev harnessservice.Event, emit func(ChatEvent)) {
	if ev.Type == harnessservice.EventSessionUpdated && ev.SessionID != "" {
		_, _ = r.store.Update(r.ctx, r.chatID, func(m *ChatMeta) {
			m.SetSessionID(chat.Provider(ev.Provider), ev.SessionID)
			m.ForkPending = false
			if m.Model == "" && ev.Model != "" {
				m.Model = ev.Model
			}
		})
	}

	chatEvent, ok := chatEventFromAgentEvent(ev)
	if ok {
		emit(chatEvent)
	}
}

// stripSubagentNotificationSummaries removes the private notification trailer
// from every subagent message in a collaboration event's data. Messages are
// decoded before matching because JSON encoders may escape the marker — Go's
// json.Marshal writes it as \u003cnotification_summary\u003e. Everything
// besides the stripped messages keeps its original bytes, so untouched
// payloads come back unchanged.
func stripSubagentNotificationSummaries(data json.RawMessage) json.RawMessage {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil {
		return data
	}
	rawStates, ok := payload["agentsStates"]
	if !ok {
		return data
	}
	var states map[string]json.RawMessage
	if err := json.Unmarshal(rawStates, &states); err != nil {
		return data
	}
	changed := false
	for threadID, rawState := range states {
		var state map[string]json.RawMessage
		if err := json.Unmarshal(rawState, &state); err != nil {
			continue
		}
		var message string
		if err := json.Unmarshal(state["message"], &message); err != nil {
			continue
		}
		visible := stripNotificationSummary(message)
		if visible == message {
			continue
		}
		encoded, err := json.Marshal(visible)
		if err != nil {
			continue
		}
		state["message"] = encoded
		if states[threadID], err = json.Marshal(state); err != nil {
			continue
		}
		changed = true
	}
	if !changed {
		return data
	}
	encodedStates, err := json.Marshal(states)
	if err != nil {
		return data
	}
	payload["agentsStates"] = encodedStates
	encoded, err := json.Marshal(payload)
	if err != nil {
		return data
	}
	return encoded
}
