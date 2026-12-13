package service

import (
	"context"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// runAudit records the start, completion, cancellation, and account use of
// every agent run, never the prompt text. A nil recorder records nothing.
type runAudit struct {
	recorder audit.Recorder
	chats    chatservice.Repository
}

// auditQuery is an audit log that can be searched, which the recorder may be.
type auditQuery interface {
	VisitQuery(context.Context, audit.Query, func(audit.Entry) error) error
}

// recordRun writes one agent-run line. The provider and project come from the
// chat record, so a run is attributable even though the audit log never sees
// the prompt text.
func (a runAudit) recordRun(ctx context.Context, action string, input StartInput, err error) {
	if a.recorder == nil {
		return
	}
	meta := audit.Meta{"chatId": string(input.ChatID)}
	if chatMeta, chatErr := a.chats.Get(ctx, input.ChatID); chatErr == nil {
		meta["provider"] = string(providerIDFromChatProvider(chatMeta.Provider))
		if chatMeta.ProjectID != "" {
			meta["projectId"] = string(chatMeta.ProjectID)
		}
	}
	if input.ApplicationInstanceID != "" {
		meta["applicationId"] = input.ApplicationID
		meta["applicationInstanceId"] = input.ApplicationInstanceID
		meta["applicationRequestId"] = input.ApplicationRequestID
	}
	entry := audit.Result(
		action,
		audit.Target{Type: audit.TargetChat, ID: string(input.ChatID)},
		meta,
		err,
	)
	if input.Actor.Email != "" {
		entry.Actor = audit.Actor{
			Email:   audit.NormalizeActorEmail(input.Actor.Email),
			IsAdmin: input.Actor.IsAdmin,
		}
	}
	a.recorder.Record(ctx, entry)
}

// recordStartedRun captures the selected account and application correlation
// once. Completion uses this same entry even if execution changes chat metadata.
func (a runAudit) recordStartedRun(ctx context.Context, input StartInput, meta ChatMeta, runID string) audit.Entry {
	detail := audit.Meta{"runId": runID, "provider": string(meta.Provider), "accountId": meta.AccountID, "projectId": string(meta.ProjectID), "applicationId": input.ApplicationID, "applicationInstanceId": input.ApplicationInstanceID, "applicationRequestId": input.ApplicationRequestID}
	entry := audit.Success(audit.ActionAgentRunStart, audit.Target{Type: audit.TargetChat, ID: string(input.ChatID)}, detail)
	entry.Actor = audit.Actor{Email: input.Actor.Email, IsAdmin: input.Actor.IsAdmin}
	a.recorder.Record(ctx, entry)
	submitted := entry
	submitted.Action = audit.ActionPromptSubmit
	a.recorder.Record(ctx, submitted)
	return entry
}

// recordCompletedRun records how the run that started ended, without the
// provider's error text.
func (a runAudit) recordCompletedRun(ctx context.Context, started audit.Entry, err error) {
	completed := started
	completed.Action = audit.ActionAgentRunComplete
	completed.OK = err == nil
	if err != nil {
		completed.Error = "agent run failed"
	}
	a.recorder.Record(ctx, completed)
}

// recordAccountUse records the provider account each attempt runs with.
func (a runAudit) recordAccountUse(ctx context.Context, input StartInput, meta ChatMeta, providerID harnessservice.ProviderID, runID string) {
	if a.recorder != nil {
		entry := audit.Success(audit.ActionAgentAccountUse, audit.Target{Type: audit.TargetChat, ID: string(input.ChatID)}, audit.Meta{"runId": runID, "projectId": string(meta.ProjectID), "provider": string(providerID), "accountId": meta.AccountID, "applicationInstanceId": input.ApplicationInstanceID, "applicationRequestId": input.ApplicationRequestID})
		entry.Actor = audit.Actor{Email: input.Actor.Email, IsAdmin: input.Actor.IsAdmin}
		a.recorder.Record(ctx, entry)
	}
}

// recordRunCancellation records a cancel request and whether a run was
// cancelled.
func (a runAudit) recordRunCancellation(ctx context.Context, id chat.ID, canceled bool) {
	if a.recorder != nil {
		a.recorder.Record(ctx, audit.Result(
			audit.ActionAgentRunCancel,
			audit.Target{Type: audit.TargetChat, ID: string(id)},
			audit.Meta{"canceled": canceled},
			nil,
		))
	}
}

// importedAccount finds the account that ran an imported turn. A completed
// run records the resolved provider account even when chat metadata used the
// implicit default. Older or expired audit records may be absent.
func (a runAudit) importedAccount(ctx context.Context, prepared chat.PreparedRun) (string, error) {
	turn := prepared.ImportedTurn
	if turn.AccountID != "" {
		return turn.AccountID, nil
	}
	reader, ok := a.recorder.(auditQuery)
	if !ok || turn.TurnID == "" || turn.CompletedAt == 0 {
		return "", nil
	}
	t := time.UnixMilli(turn.CompletedAt)
	query := audit.Query{Action: audit.ActionAgentRunComplete, Target: string(prepared.ChatID), From: t.Add(-time.Hour), To: t.Add(time.Hour)}
	var owner string
	err := reader.VisitQuery(ctx, query, func(e audit.Entry) error {
		if !e.OK || e.Target.Type != audit.TargetChat || e.Action != audit.ActionAgentRunComplete ||
			e.Meta["runId"] != turn.TurnID || e.Meta["provider"] != string(prepared.Provider) {
			return nil
		}
		account, _ := e.Meta["accountId"].(string)
		if account == "" {
			return nil
		}
		if owner != "" && owner != account {
			return harness.ErrUnverifiedSession
		}
		owner = account
		return nil
	})
	return owner, err
}
