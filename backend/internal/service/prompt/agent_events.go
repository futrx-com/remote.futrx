package prompt

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	serviceusage "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

func (rnr *Service) emitAgentEvent(
	ctx context.Context,
	id servicechat.ID,
	ev harness.Event,
	emit func(ChatEvent),
) {
	if ev.Type == harness.EventSessionUpdated && ev.SessionID != "" {
		_, _ = rnr.store.Update(ctx, id, func(m *ChatMeta) {
			m.SetSessionID(servicechat.Provider(ev.Provider), ev.SessionID)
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

func withDefaultProvider(ev harness.Event, provider harness.ProviderID) harness.Event {
	if ev.Provider == "" {
		ev.Provider = provider
	}
	return ev
}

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
		out.SetSession(servicechat.Provider(ev.Provider), ev.SessionID)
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
		out.Provider = servicechat.Provider(ev.Provider)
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
		out.Provider = servicechat.Provider(ev.Provider)
		out.Usage = ev.Usage
	case harness.EventRunFailed, harness.EventError:
		out.Type = "error"
		out.Message = ev.Message
	default:
		return ChatEvent{}, false
	}
	return out, true
}

func agentEventMessageID(event harness.Event) string {
	if event.MessageID != "" {
		return event.MessageID
	}
	return event.ItemID
}

// ledgerRun is the run-scoped context a usage entry needs. It is captured
// once per prompt so the per-event hook stays allocation free.
type ledgerRun struct {
	runID                string
	chatID               servicechat.ID
	projectID            string
	userEmail            string
	model                string
	applicationID        string
	applicationRequestID string
}

// recordQuota files a subscription window the CLI mentioned mid-run under the
// provider account the run used.
//
// It is separate from recordRunUsage because the two measure different things:
// the ledger counts what this platform spent, and this is the vendor saying
// how much of the account's plan is left across everywhere it is used.
func (rnr *Service) recordQuota(ctx context.Context, ev harness.Event) {
	if rnr.quota == nil || ev.Type != harness.EventQuotaUpdated || ev.Quota == nil {
		return
	}
	// A cancelled prompt must not throw away a reading that arrived before the
	// cancel: the window is real whether or not the turn finished.
	rnr.quota.Record(context.WithoutCancel(ctx), ev.Provider, ev.AccountID, *ev.Quota)
}

// recordRunUsage forwards a finished turn to the usage ledger. Only completed
// runs are recorded: a failed turn's token counts are not persisted in the
// chat event log, so counting them here would make the ledger impossible to
// rebuild from disk.
func (rnr *Service) recordRunUsage(ctx context.Context, run ledgerRun, ev harness.Event) {
	if rnr.usage == nil || ev.Type != harness.EventRunCompleted {
		return
	}
	at := ev.T
	if at == 0 {
		at = time.Now().UnixMilli()
	}
	// The turn is over, so a cancelled request context must not stop the
	// ledger write that describes it.
	rnr.usage.RecordRun(context.WithoutCancel(ctx), serviceusage.RunEvent{
		At:                   at,
		ChatID:               string(run.chatID),
		ProjectID:            run.projectID,
		RunID:                run.runID,
		UserEmail:            run.userEmail,
		ApplicationID:        run.applicationID,
		ApplicationRequestID: run.applicationRequestID,
		Provider:             string(ev.Provider),
		Model:                run.model,
		Usage:                ev.Usage,
	})
}

// newLedgerRunID identifies one prompt run across the events it produces.
func newLedgerRunID() string {
	var raw [8]byte
	if _, err := crand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(raw[:])
}

func (s *Service) handoffUsage(ledger ledgerRun) compaction.Usage {
	return func(ctx context.Context, src servicechat.NativeSource) func(harness.Event) {
		ledger.runID, ledger.model = newLedgerRunID(), src.Model
		return func(event harness.Event) { s.recordQuota(ctx, event); s.recordRunUsage(ctx, ledger, event) }
	}
}
