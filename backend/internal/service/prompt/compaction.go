package prompt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func (s *Service) handoffInput(ctx context.Context, a *providerAttempt, prepared chat.PreparedRun, adapter harness.HistoryInputAdapter) (string, string, error) {
	dst, h, src := a.request, prepared.History, prepared.Source
	if src == nil {
		return adapter.HistoryInput(h, dst.Prompt)
	}
	// A missing receiver session can retry the same boundary with a fresh
	// receiver. Reuse the already completed native operation for that attempt.
	if len(a.compactedContext) == 0 || a.compactedSource != *src {
		items, err := s.compactSource(ctx, dst, *src, a.ledger)
		if err != nil {
			return "", "", err
		}
		a.compactedContext, a.compactedSource = items, *src
	}
	h.Records = []conversation.Record{{
		Kind: "handoff_context", Provider: string(src.Provider),
		Seq: h.ThroughSeq, Data: a.compactedContext,
	}}
	input, _, err := adapter.HistoryInput(h, dst.Prompt)
	return input, "native_context_v2", err
}

func (s *Service) compactSource(ctx context.Context, dst harness.RunRequest, src chat.NativeSource, ledger ledgerRun) (json.RawMessage, error) {
	if src.SessionID == "" {
		return nil, fmt.Errorf("%s has no retained native session at this handoff boundary", src.Provider)
	}
	sender := s.harnesses.Lookup(src.Provider)
	if sender == nil {
		return nil, fmt.Errorf("handoff giver %q is unavailable", src.Provider)
	}
	compactor, ok := sender.(harness.NativeCompactor)
	if !ok {
		return nil, fmt.Errorf("%s cannot export retained post-compaction context through its headless interface", src.Provider)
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
		Preferences:          harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	}
	ledger.runID, ledger.model = newLedgerRunID(), req.Model
	var items json.RawMessage
	var complete, failed bool
	finishHandoff := s.hub.BeginHandoffCompaction(ledger.chatID, src.Provider, dst.Provider)
	defer finishHandoff()
	err := compactor.CompactNative(ctx, req, func(e harness.Event) {
		e = withDefaultProvider(e, src.Provider)
		if e.AccountID == "" {
			e.AccountID = src.AccountID
		}
		s.recordQuota(ctx, e)
		s.recordRunUsage(ctx, ledger, e)
		switch e.Type {
		case harness.EventCompactionContext:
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
		return nil, fmt.Errorf("%s native handoff compaction: %v", src.Provider, err)
	}
	var entries []map[string]json.RawMessage
	if failed || !complete || json.Unmarshal(items, &entries) != nil || len(entries) == 0 {
		return nil, fmt.Errorf("%s did not export a complete post-compaction context", src.Provider)
	}
	for _, entry := range entries {
		if len(entry) == 0 {
			return nil, fmt.Errorf("%s returned an empty post-compaction item", src.Provider)
		}
	}
	return items, nil
}
