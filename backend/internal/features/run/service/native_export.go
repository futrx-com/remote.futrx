package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// compactionUnavailable reports whether a native export failed for a reason
// that a reduced history can still work around.
func compactionUnavailable(err error) bool {
	return errors.Is(err, harnessservice.ErrCompactionQuota) || errors.Is(err, harnessservice.ErrCompactionUnavailable) || errors.Is(err, harnessservice.ErrContextLimit)
}

// readExport runs a native export and returns its receipt: a complete,
// non-empty native context, or the reason there is none.
func readExport(ctx context.Context, src chat.NativeSource, export func(context.Context, func(harnessservice.Event)) error, observe func(harnessservice.Event)) (harnessservice.Event, error) {
	var receipt harnessservice.Event
	var complete, failed, overflow, quota bool
	err := export(ctx, func(e harnessservice.Event) {
		if observe != nil {
			if e.Provider == "" {
				e.Provider = src.Provider
			}
			if e.AccountID == "" {
				e.AccountID = src.AccountID
			}
			observe(e)
		}
		if e.Type == harnessservice.EventRunFailed || e.Type == harnessservice.EventError && e.Status != "retrying" {
			overflow = overflow || harnesscompaction.NativeLimit(e)
			quota = quota || e.Subtype == "quota_limit"
		}
		switch e.Type {
		case harnessservice.EventNativeContext:
			if receipt.Data != nil || len(e.Data) == 0 {
				failed = true
			}
			receipt = e
		case harnessservice.EventRunCompleted:
			complete = true
		case harnessservice.EventRunInterrupted, harnessservice.EventRunFailed, harnessservice.EventInteractionRequest, harnessservice.EventToolStarted:
			failed = true
		}
	})
	if ctx.Err() != nil {
		return harnessservice.Event{}, ctx.Err()
	}
	if quota && (err != nil || failed || !complete) {
		return harnessservice.Event{}, harnessservice.ErrCompactionQuota
	}
	if overflow && (err != nil || failed || !complete) {
		return harnessservice.Event{}, harnessservice.ErrContextLimit
	}
	// A missing giver session must never trigger recovery of the receiver.
	if err != nil {
		if errors.Is(err, harnessservice.ErrSessionNotFound) {
			return harnessservice.Event{}, fmt.Errorf("%w: %s native session is missing", harnessservice.ErrCompactionUnavailable, src.Provider)
		}
		if compactionUnavailable(err) {
			return harnessservice.Event{}, fmt.Errorf("%s native handoff export: %w", src.Provider, err)
		}
		return harnessservice.Event{}, fmt.Errorf("%s native handoff export: %v", src.Provider, err)
	}
	var entries []map[string]json.RawMessage
	if failed || !complete || json.Unmarshal(receipt.Data, &entries) != nil || len(entries) == 0 {
		return harnessservice.Event{}, fmt.Errorf("%s did not export a complete native context", src.Provider)
	}
	for _, entry := range entries {
		if len(entry) == 0 {
			return harnessservice.Event{}, fmt.Errorf("%s returned an empty post-compaction item", src.Provider)
		}
	}
	return receipt, nil
}
