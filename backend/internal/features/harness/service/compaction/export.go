package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// compactionUnavailable reports whether err means native compaction cannot be
// used (quota exhausted, unsupported, or over the context limit), so callers
// fall back to another way of fitting the history instead of failing.
func compactionUnavailable(err error) bool {
	return errors.Is(err, service.ErrCompactionQuota) || errors.Is(err, service.ErrCompactionUnavailable) || errors.Is(err, service.ErrContextLimit)
}

// readExport runs export and returns its single native-context event once the
// run completes with a non-empty list of non-empty items. Events go to observe,
// if set, with src's provider and account filled in. Failures map to
// ErrCompactionQuota, ErrContextLimit, or ErrCompactionUnavailable when the
// giver session is missing; any other failure is a plain error.
func readExport(ctx context.Context, src chat.NativeSource, export func(context.Context, func(service.Event)) error, observe func(service.Event)) (service.Event, error) {
	var receipt service.Event
	var complete, failed, overflow, quota bool
	err := export(ctx, func(e service.Event) {
		if observe != nil {
			if e.Provider == "" {
				e.Provider = src.Provider
			}
			if e.AccountID == "" {
				e.AccountID = src.AccountID
			}
			observe(e)
		}
		if e.Type == service.EventRunFailed || e.Type == service.EventError && e.Status != "retrying" {
			overflow = overflow || NativeLimit(e)
			quota = quota || e.Subtype == "quota_limit"
		}
		switch e.Type {
		case service.EventNativeContext:
			if receipt.Data != nil || len(e.Data) == 0 {
				failed = true
			}
			receipt = e
		case service.EventRunCompleted:
			complete = true
		case service.EventRunInterrupted, service.EventRunFailed, service.EventInteractionRequest, service.EventToolStarted:
			failed = true
		}
	})
	if ctx.Err() != nil {
		return service.Event{}, ctx.Err()
	}
	if quota && (err != nil || failed || !complete) {
		return service.Event{}, service.ErrCompactionQuota
	}
	if overflow && (err != nil || failed || !complete) {
		return service.Event{}, service.ErrContextLimit
	}
	// A missing giver session must never trigger recovery of the receiver.
	if err != nil {
		if errors.Is(err, service.ErrSessionNotFound) {
			return service.Event{}, fmt.Errorf("%w: %s native session is missing", service.ErrCompactionUnavailable, src.Provider)
		}
		if compactionUnavailable(err) {
			return service.Event{}, fmt.Errorf("%s native handoff export: %w", src.Provider, err)
		}
		return service.Event{}, fmt.Errorf("%s native handoff export: %v", src.Provider, err)
	}
	var entries []map[string]json.RawMessage
	if failed || !complete || json.Unmarshal(receipt.Data, &entries) != nil || len(entries) == 0 {
		return service.Event{}, fmt.Errorf("%s did not export a complete native context", src.Provider)
	}
	for _, entry := range entries {
		if len(entry) == 0 {
			return service.Event{}, fmt.Errorf("%s returned an empty post-compaction item", src.Provider)
		}
	}
	return receipt, nil
}
