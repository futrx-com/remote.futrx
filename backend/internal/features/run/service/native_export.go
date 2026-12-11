package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// compactionUnavailable reports whether a native export failed for a reason
// that a reduced history can still work around.
func compactionUnavailable(err error) bool {
	return errors.Is(err, harness.ErrCompactionQuota) || errors.Is(err, harness.ErrCompactionUnavailable) || errors.Is(err, harness.ErrContextLimit)
}

// readExport runs a native export and returns its receipt: a complete,
// non-empty native context, or the reason there is none.
func readExport(ctx context.Context, src chatservice.NativeSource, export func(context.Context, func(harness.Event)) error, observe func(harness.Event)) (harness.Event, error) {
	var receipt harness.Event
	var complete, failed, overflow, quota bool
	err := export(ctx, func(e harness.Event) {
		if observe != nil {
			if e.Provider == "" {
				e.Provider = src.Provider
			}
			if e.AccountID == "" {
				e.AccountID = src.AccountID
			}
			observe(e)
		}
		if e.Type == harness.EventRunFailed || e.Type == harness.EventError && e.Status != "retrying" {
			overflow = overflow || NativeLimit(e)
			quota = quota || e.Subtype == "quota_limit"
		}
		switch e.Type {
		case harness.EventNativeContext:
			if receipt.Data != nil || len(e.Data) == 0 {
				failed = true
			}
			receipt = e
		case harness.EventRunCompleted:
			complete = true
		case harness.EventRunInterrupted, harness.EventRunFailed, harness.EventInteractionRequest, harness.EventToolStarted:
			failed = true
		}
	})
	if ctx.Err() != nil {
		return harness.Event{}, ctx.Err()
	}
	if quota && (err != nil || failed || !complete) {
		return harness.Event{}, harness.ErrCompactionQuota
	}
	if overflow && (err != nil || failed || !complete) {
		return harness.Event{}, harness.ErrContextLimit
	}
	// A missing giver session must never trigger recovery of the receiver.
	if err != nil {
		if errors.Is(err, harness.ErrSessionNotFound) {
			return harness.Event{}, fmt.Errorf("%w: %s native session is missing", harness.ErrCompactionUnavailable, src.Provider)
		}
		if compactionUnavailable(err) {
			return harness.Event{}, fmt.Errorf("%s native handoff export: %w", src.Provider, err)
		}
		return harness.Event{}, fmt.Errorf("%s native handoff export: %v", src.Provider, err)
	}
	var entries []map[string]json.RawMessage
	if failed || !complete || json.Unmarshal(receipt.Data, &entries) != nil || len(entries) == 0 {
		return harness.Event{}, fmt.Errorf("%s did not export a complete native context", src.Provider)
	}
	for _, entry := range entries {
		if len(entry) == 0 {
			return harness.Event{}, fmt.Errorf("%s returned an empty post-compaction item", src.Provider)
		}
	}
	return receipt, nil
}
