package prompt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/service/compaction"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

const directContextDelivery = "native_context_direct"

func (s *Service) handoffInput(ctx context.Context, a *providerAttempt, prepared chat.PreparedRun, adapter harness.HistoryInputAdapter) (string, string, error) {
	dst, h, src := a.request, prepared.History, prepared.Source
	if src == nil {
		return adapter.HistoryInput(h, dst.Prompt)
	}
	if a.compactedSource != *src {
		a.compactedSource, a.directContext, a.compactedContext = *src, nil, nil
	}
	render := func(items json.RawMessage) (string, error) {
		h.Records = []conversation.Record{{Kind: "handoff_context", Provider: string(src.Provider), Seq: h.ThroughSeq, Data: items}}
		input, _, err := adapter.HistoryInput(h, dst.Prompt)
		return input, err
	}
	if !a.overflow {
		if a.directContext == nil {
			items, err := s.exportSource(ctx, dst, *src, a.ledger, false)
			if err != nil {
				return "", "", err
			}
			a.directContext = items
		}
		input, err := render(harness.UnseenNativeContext(a.directContext, h, dst.Provider, prepared.FirstUnseenPrompt))
		if err != nil {
			return "", "", err
		}
		if !s.exceedsReceiverWindow(ctx, dst, prepared.ContextTokens, input, compaction.ConfigFor(adapter)) {
			return input, directContextDelivery, nil
		}
	}
	if a.compactedContext == nil {
		items, err := s.exportSource(ctx, dst, *src, a.ledger, true)
		if err != nil {
			return "", "", err
		}
		a.compactedContext = items
	}
	input, err := render(a.compactedContext)
	if err == nil && s.exceedsReceiverWindow(ctx, dst, prepared.ContextTokens, input, compaction.ConfigFor(adapter)) {
		return "", "", errors.New("native compacted handoff still exceeds the recipient's available context")
	}
	return input, "native_context_v2", err
}

func (s *Service) exportSource(ctx context.Context, dst harness.RunRequest, src chat.NativeSource, ledger ledgerRun, compact bool) (json.RawMessage, error) {
	if src.SessionID == "" {
		return nil, fmt.Errorf("%s has no retained native session at this handoff boundary", src.Provider)
	}
	sender := s.harnesses.Lookup(src.Provider)
	if sender == nil {
		return nil, fmt.Errorf("handoff giver %q is unavailable", src.Provider)
	}
	factory := compaction.ConfigFor(sender).NewCompactor
	if factory == nil {
		return nil, fmt.Errorf("%s cannot export retained native context through its headless interface", src.Provider)
	}
	if s.accountAccess != nil {
		account, err := s.accountAccess.Resolve(ctx, src.Provider, src.AccountID)
		if err != nil {
			return nil, err
		}
		if account != src.AccountID {
			return nil, errors.New("the original handoff account is unavailable")
		}
	}
	req := harness.RunRequest{
		Provider:             src.Provider,
		AccountID:            src.AccountID,
		Model:                src.Model,
		ProjectID:            dst.ProjectID,
		Cwd:                  dst.Cwd,
		ConversationID:       dst.ConversationID,
		NativeConversationID: src.ConversationID,
		ResumeID:             src.SessionID,
		NativeCheckpoint:     src.Checkpoint,
		Fork:                 true,

		Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	}
	ledger.runID, ledger.model = newLedgerRunID(), req.Model
	var items json.RawMessage
	var complete, failed bool
	if compact {
		finishHandoff := s.hub.BeginHandoffCompaction(ledger.chatID, src.Provider, dst.Provider)
		defer finishHandoff()
	}
	child := factory(req)
	export := child.Read
	if compact {
		export = child.Compact
	}
	err := export(ctx, func(e harness.Event) {
		e = withDefaultProvider(e, src.Provider)
		if e.AccountID == "" {
			e.AccountID = src.AccountID
		}
		if compact {
			s.recordQuota(ctx, e)
			s.recordRunUsage(ctx, ledger, e)
		}
		switch e.Type {
		case harness.EventNativeContext:
			if items != nil || len(e.Data) == 0 {
				failed = true
			}
			items = e.Data
		case harness.EventRunCompleted:
			complete = true
		case harness.EventRunInterrupted, harness.EventRunFailed, harness.EventInteractionRequest, harness.EventToolStarted:
			failed = true
		}
	})
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	// A missing giver session must never trigger recovery of the receiver.
	if err != nil {
		return nil, fmt.Errorf("%s native handoff export: %v", src.Provider, err)
	}
	var entries []map[string]json.RawMessage
	if failed || !complete || json.Unmarshal(items, &entries) != nil || len(entries) == 0 {
		return nil, fmt.Errorf("%s did not export a complete native context", src.Provider)
	}
	for _, entry := range entries {
		if len(entry) == 0 {
			return nil, fmt.Errorf("%s returned an empty post-compaction item", src.Provider)
		}
	}
	return items, nil
}
