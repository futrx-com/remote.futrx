package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
)

// Handoff prepares one user send for its receiver, across every retry of
// that send. It keeps the giver's source snapshot and how far history has
// been reduced, so a retry continues from the last rejected candidate.
type Handoff struct {
	receiver          harnesscompaction.Config
	compaction        *Compaction
	usage             HandoffUsage
	source            chat.NativeSource
	child             harnesscompaction.Compactor
	direct, compacted json.RawMessage
	retryCompacted    bool
	retryableDelivery bool
	incoming          *incomingHistory
	incomingAfterSeq  int64
	triedGiver        bool
	tailAfterSeq      int64
	tail              []harness.HistoryRecord
	// rejections counts the receiver's rejections of this send as too long.
	rejections int
	// unseen are the retained records after a returning receiver's
	// bookmark, unseenAfterSeq.
	unseenAfterSeq int64
	unseen         []harness.HistoryRecord
}

// Prepare reads before compacting. The only reasons to compact are a measured
// overflow on the actual outgoing prompt or a safe native rejection on delivery.
func (h *Handoff) Prepare(ctx context.Context, prepared chat.PreparedRun, dst *harnessservice.RunRequest, adapter harnessservice.HistoryInputAdapter) (string, string, error) {
	h.retryableDelivery = false
	h.receiver = harnesscompaction.ConfigFor(adapter)
	recovering := prepared.Source == nil
	if recovering && (len(prepared.History.Records) == 0 || dst.RequireAccountHome) {
		return adapter.HistoryInput(prepared.History, dst.Prompt)
	}
	giver := dst.Provider
	var incoming json.RawMessage
	giverAccount := dst.AccountID
	if src := prepared.Source; src != nil {
		giver, giverAccount = src.Provider, src.AccountID
		var err error
		incoming, err = h.giverHistory(ctx, prepared, *dst)
		if err == nil {
			incoming, err = withoutInlineMedia(incoming, h.mediaSaver(ctx, prepared.ChatID, dst.Model))
		}
		if err != nil {
			return "", "", err
		}
	}
	capacity := h.compaction.capacity(ctx, *dst, h.receiver)
	historyFor := func(items json.RawMessage) harness.History {
		history := prepared.History
		history.Records = nil
		if len(items) > 0 {
			history.Records = []harness.HistoryRecord{{Kind: "handoff_context", Provider: string(giver), AccountID: giverAccount, Seq: history.ThroughSeq, Data: items}}
		}
		return history
	}
	render := func(history harness.History, method string) (string, string, error) {
		dst.HistoryPrefix = ""
		input, _, err := adapter.HistoryInput(history, dst.Prompt)
		var staged string
		if len(history.Records) > 0 && h.receiver.NativeHistoryImport && errors.Is(err, harnessservice.ErrPromptTransportLimit) {
			dst.HistoryPrefix, _, err = harnessservice.PromptWithHistory(history, "")
			input, method = dst.Prompt, harnessservice.StagedContextDelivery
			staged = harnessservice.StagedHistoryPreamble + dst.HistoryPrefix
		}
		if err != nil {
			return "", "", err
		}
		occupied := prepared.ContextTokens
		if h.receiver.Rules.Auto.Enabled || (len(history.Records) == 0 && h.receiver.ProbeIncoming != nil) {
			// The receiver makes room in its own context: its CLI compacts
			// itself, or it can compact its prior history. Only what is
			// handed over must fit.
			occupied = 0
		}
		var instructions string
		if occupied == 0 {
			instructions = dst.Instructions.Text()
		}
		err = capacity.check(occupied, input, instructions, staged)
		if errors.Is(err, run.ErrUnmeasuredHandoff) {
			// The receiver decides whether an unmeasured candidate fits.
			err = nil
		}
		return input, method, err
	}
	// The current request must fit on its own, including turn/start limits.
	// Only retained history can be staged, reduced or trimmed.
	if _, _, err := render(historyFor(nil), run.DirectContextDelivery); err != nil {
		if !handoffTooLarge(err) {
			return "", "", err
		}
		return "", "", fmt.Errorf("current request does not fit the receiver on its own; shorten it or attach long text as a file: %w", err)
	}
	if !h.retryCompacted {
		history, method := prepared.History, harnessservice.PromptContextDelivery
		if !recovering {
			history, method = historyFor(incoming), run.DirectContextDelivery
		}
		input, method, err := render(history, method)
		if err == nil {
			h.retryableDelivery = !dst.RequireAccountHome
			return input, method, nil
		}
		if !handoffTooLarge(err) {
			return "", "", err
		}
	}
	h.retryCompacted = true
	if dst.RequireAccountHome {
		return "", "", harness.ErrUnverifiedSession
	}
	if progress := h.compaction.deps.Progress; progress != nil {
		defer progress.BeginHandoffCompaction(prepared.ChatID, giver, dst.Provider)()
	}
	// The receiver's rules order what is done with history that does not
	// fit; each fallback applies only where the CLIs can take it.
	rules := h.receiver.Rules.Handoff
	for _, fallback := range rules.Fallbacks {
		switch fallback {
		case harnesscompaction.FallbackCompactGiver:
			if recovering || h.child == nil || h.triedGiver {
				continue
			}
			h.triedGiver = true
			compacted, err := h.compactGiver(ctx, prepared.ChatID)
			if err != nil && !compactionUnavailable(err) {
				return "", "", err
			}
			if err != nil {
				// The giver cannot compact now (out of quota or signed
				// out); the history is left to the next fallback.
				continue
			}
			h.compacted = compacted
			incoming, err = appendRetained(h.compacted, h.tail)
			if err == nil {
				incoming, err = withoutInlineMedia(incoming, h.mediaSaver(ctx, prepared.ChatID, dst.Model))
			}
			if err != nil {
				return "", "", err
			}
			input, method, err := render(historyFor(incoming), "native_context_v2")
			if !handoffTooLarge(err) {
				h.retryableDelivery = err == nil
				return input, method, err
			}
		case harnesscompaction.FallbackCompactReceiver:
			if h.receiver.ProbeIncoming == nil {
				continue
			}
			rows, err := h.incomingRows(ctx, prepared, dst.Model, recovering, incoming)
			if err != nil {
				return "", "", err
			}
			winner, err := h.compactOnReceiver(ctx, *dst, rows, historyFor)
			if err != nil {
				return "", "", err
			}
			if winner == "" {
				continue
			}
			dst.ResumeID, dst.NativeCheckpoint, dst.HistoryPrefix = winner, "", ""
			dst.RestoreCompactedSession, dst.Fork = true, false
			return dst.Prompt, harnessservice.StagedContextDelivery, nil
		case harnesscompaction.FallbackTrim:
			if h.incoming == nil || h.incomingAfterSeq != prepared.History.AfterSeq {
				rows, err := h.incomingRows(ctx, prepared, dst.Model, recovering, incoming)
				if err != nil {
					return "", "", err
				}
				items, err := newIncomingHistory(ctx, rows, rules)
				if err != nil {
					return "", "", err
				}
				h.incoming, h.incomingAfterSeq = items, prepared.History.AfterSeq
			}
			input, method, err := h.incoming.fit(ctx, func(items json.RawMessage) (string, string, error) {
				return render(historyFor(items), "native_context_reduced")
			})
			if err == nil && !h.incoming.hasHistory() {
				if h.rejections > 0 {
					// The receiver itself rejected every smaller candidate,
					// so the message alone may be what does not fit.
					return "", "", fmt.Errorf("%w: %w", run.ErrHandoffKeptOverflowing, run.ErrNoHistoryFits)
				}
				return "", "", run.ErrNoHistoryFits
			}
			h.retryableDelivery = err == nil
			return input, method, err
		}
	}
	return "", "", run.ErrNoHistoryFits
}

// mediaSaver returns how the chat id saves media taken out of history
// handed to model, or nil without a media store, which leaves it only noted.
// A model that cannot view images is given no files.
func (h *Handoff) mediaSaver(ctx context.Context, id chat.ID, model string) saveMedia {
	if views := h.receiver.ViewsImages; views != nil && !views(model) {
		return func(string, []byte) (string, error) { return "", run.ErrReceiverViewsNoImages }
	}
	media := h.compaction.deps.Media
	if media == nil {
		return nil
	}
	return func(mediaType string, data []byte) (string, error) {
		return media.SaveChatFile(ctx, string(id), mediaFileName(mediaType, data), data)
	}
}

// incomingRows returns the history rows a fallback works on: for a recovery,
// the retained branch range, which starts after a verified checkpoint when
// one exists, or at the beginning of the branch otherwise, with its media
// taken out for model; for a handoff, incoming, the giver's.
func (h *Handoff) incomingRows(ctx context.Context, prepared chat.PreparedRun, model string, recovering bool, incoming json.RawMessage) (json.RawMessage, error) {
	if !recovering {
		return incoming, nil
	}
	rows, err := json.Marshal(prepared.History.Records)
	if err != nil {
		return nil, err
	}
	return withoutInlineMedia(rows, h.mediaSaver(ctx, prepared.ChatID, model))
}

// NewDelivery starts observing one receiver attempt.
func (h *Handoff) NewDelivery() Delivery {
	return Delivery{retryable: h.mayRetry(), isContextLimit: h.receiver.IsContextLimit}
}

// mayRetry reports whether the prepared delivery may be sent again with less
// history if the receiver rejects it as too long: the receiver's rules allow
// it, and there is a smaller candidate to send.
func (h *Handoff) mayRetry() bool {
	return h.retryableDelivery && h.receiver.Rules.Handoff.RetryOnOverflow
}

// RetryAfterOverflow reports whether err is a native rejection that should
// advance to the next candidate. A native rejection advances the candidate
// only before any receiver work, and only when the receiver's rules allow a
// retry.
func (h *Handoff) RetryAfterOverflow(err error) bool {
	if !h.mayRetry() || !errors.Is(err, harnessservice.ErrContextLimit) {
		return false
	}
	h.rejections++
	h.retryableDelivery = false
	if h.incoming != nil {
		h.incoming.reject()
	}
	h.retryCompacted = true
	return true
}

// giverUnavailable reports why the sender may not use the giver's account,
// or nil when it may.
func (h *Handoff) giverUnavailable(ctx context.Context, src chat.NativeSource) error {
	if h.compaction.deps.Accounts == nil {
		return nil
	}
	account, err := h.compaction.deps.Accounts.Resolve(ctx, src.Provider, src.AccountID)
	if err != nil {
		return fmt.Errorf("%w: %w", run.ErrGiverAccountUnavailable, err)
	}
	if account != src.AccountID {
		return run.ErrGiverAccountUnavailable
	}
	return nil
}

// giverHistory reads the giver's native context and the retained turns after
// it. A completed checkpoint covers only a prefix when the giver accepted or
// produced more data before an interruption. Read the remainder on demand.
func (h *Handoff) giverHistory(ctx context.Context, prepared chat.PreparedRun, dst harnessservice.RunRequest) (json.RawMessage, error) {
	src := *prepared.Source
	// The giver's native context belongs to the account that produced it. A
	// sender who cannot use that account, such as another member of a shared
	// chat, gets none of it: no export, no giver compaction. The receiver gets
	// Remote's records of the chat instead, which every participant already
	// reads. An account home cannot be rebuilt from those records.
	unavailable := h.giverUnavailable(ctx, src)
	if unavailable != nil && dst.RequireAccountHome {
		return nil, unavailable
	}
	if h.source != src {
		h.source = src
		h.child = h.compaction.newCompactor(dst, src)
		h.direct, h.compacted, h.incoming, h.tail, h.unseen = nil, nil, nil, nil, nil
		h.retryCompacted, h.triedGiver = false, false
	}
	if unavailable != nil {
		h.child, h.direct, h.compacted = nil, nil, nil
	}
	if h.child != nil && h.direct == nil {
		snapshot, err := readExport(ctx, src, h.child.Read, nil)
		if err != nil && !compactionUnavailable(err) {
			return nil, err
		}
		if err != nil {
			h.child = nil
		}
		h.direct = snapshot.Data
	}

	prefix := h.compacted
	after := max(src.NativeThroughSeq, prepared.History.AfterSeq)
	// A receiver returning to the chat already holds the history through its
	// bookmark. When the giver's native context repeats some of it, in a
	// handoff from a third harness, and its unseen turns cannot be cut from
	// that context, the receiver gets Remote's records of those turns
	// instead of everything again.
	returning := false
	if h.direct == nil {
		if dst.RequireAccountHome {
			return nil, harness.ErrUnverifiedSession
		}
		after = prepared.History.AfterSeq
	} else if prefix == nil {
		var cut bool
		prefix, cut = unseenNativeContext(h.direct, prepared.History, dst.Provider, dst.AccountID, prepared.FirstUnseenPrompt)
		returning = !cut && repeatsSeenHistory(h.direct, prepared.History)
	}
	native := prefix
	if after >= src.EvidenceSeq {
		h.tail = nil
		if prefix == nil {
			return nil, errors.New("no verified conversation history is available for this handoff")
		}
	} else {
		if dst.RequireAccountHome {
			return nil, harness.ErrUnverifiedSession
		}
		if h.tail == nil || h.tailAfterSeq != after {
			if prepared.ReadRetained == nil {
				return nil, errors.New("retained conversation history is unavailable")
			}
			tail, err := prepared.ReadRetained(ctx, after)
			if err != nil {
				return nil, err
			}
			if len(tail) == 0 {
				return nil, errors.New("cannot reconstruct the retained giver turn after its last native checkpoint")
			}
			h.tail, h.tailAfterSeq = tail, after
		}
		var err error
		if native, err = appendRetained(prefix, h.tail); err != nil {
			return nil, err
		}
	}
	if !returning || dst.RequireAccountHome {
		return native, nil
	}
	unseen, err := h.unseenRetained(ctx, prepared)
	if err != nil || unseen == nil {
		return native, err
	}
	return unseen, nil
}

// unseenRetained returns Remote's retained records of the turns after a
// returning receiver's bookmark, or nil when it has none.
func (h *Handoff) unseenRetained(ctx context.Context, prepared chat.PreparedRun) (json.RawMessage, error) {
	if prepared.ReadRetained == nil {
		return nil, nil
	}
	if bookmark := prepared.History.AfterSeq; h.unseen == nil || h.unseenAfterSeq != bookmark {
		records, err := prepared.ReadRetained(ctx, bookmark)
		if err != nil {
			return nil, err
		}
		h.unseen, h.unseenAfterSeq = records, bookmark
	}
	if len(h.unseen) == 0 {
		return nil, nil
	}
	return appendRetained(nil, h.unseen)
}

// compactGiver returns the giver's compacted context: the one an earlier
// send of the chat id made from the same giver state, or a new compaction,
// kept for a later send.
func (h *Handoff) compactGiver(ctx context.Context, id chat.ID) (json.RawMessage, error) {
	if data := h.compaction.compacted.get(id, h.source); data != nil {
		return data, nil
	}
	snapshot, err := h.export(ctx, h.source, h.child.Compact)
	if err != nil {
		return nil, err
	}
	h.compaction.compacted.put(id, h.source, snapshot.Data)
	return snapshot.Data, nil
}

// export runs a native export, accounting for its inference when the
// handoff has a usage stream.
func (h *Handoff) export(ctx context.Context, src chat.NativeSource, compact func(context.Context, func(harnessservice.Event)) error) (harnessservice.Event, error) {
	var observe func(harnessservice.Event)
	if h.usage != nil {
		observe = h.usage(ctx, src)
	}
	return readExport(ctx, src, compact, observe)
}

// compactOnReceiver returns the archived receiver session that compacted the
// largest newest part of original, or "" when nothing fits.
func (h *Handoff) compactOnReceiver(ctx context.Context, dst harnessservice.RunRequest, original json.RawMessage, historyFor func(json.RawMessage) harness.History) (string, error) {
	history, err := newIncomingHistory(ctx, original, h.receiver.Rules.Handoff)
	if err != nil {
		return "", err
	}
	src := chat.NativeSource{Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model}
	compact := func(items json.RawMessage) (string, error) {
		req := dst
		prefix, _, err := harnessservice.PromptWithHistory(historyFor(items), "")
		if err != nil {
			return "", err
		}
		req.ContextOperation, req.HistoryPrefix, req.Prompt = harnessservice.CompactIncomingContext, prefix, ""
		req.Fork = req.ResumeID != ""
		req.InteractionResponses = nil
		receipt, err := h.export(ctx, src, func(ctx context.Context, emit func(harnessservice.Event)) error {
			return h.receiver.ProbeIncoming(ctx, req, emit)
		})
		if err != nil {
			return "", err
		}
		if receipt.SessionID == "" || receipt.SessionID == req.ResumeID {
			return "", errors.New("receiver did not export an isolated compacted session")
		}
		return receipt.SessionID, nil
	}
	return history.compactLargest(ctx, original, compact)
}

// appendRetained appends only the verified rows beyond the native boundary.
// Keep native entries and portable records in order through every reduction
// attempt.
func appendRetained(native json.RawMessage, tail []harness.HistoryRecord) (json.RawMessage, error) {
	if len(tail) == 0 {
		return native, nil
	}
	var rows []json.RawMessage
	if native != nil {
		if err := json.Unmarshal(native, &rows); err != nil {
			return nil, err
		}
	}
	for _, record := range tail {
		raw, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		rows = append(rows, raw)
	}
	return json.Marshal(rows)
}
