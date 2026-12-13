package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// incomingHistory belongs to one handoff. Retain the reduced rows across native
// rejections so a retry only needs to marshal the remaining suffix.
type incomingHistory struct {
	rows          []json.RawMessage
	starts        []int
	group         int
	omittedOutput bool
	excerpt       bool
	excerptStart  int
	newestText    string
	newestRole    string
}

// renderHistory renders one candidate history for the receiver.
type renderHistory func(json.RawMessage) (string, string, error)

// handoffTooLarge reports whether err means a candidate does not fit the
// receiver.
func handoffTooLarge(err error) bool {
	return errors.Is(err, harnessservice.ErrContextLimit) || errors.Is(err, harnessservice.ErrPromptTransportLimit)
}

// newIncomingHistory reads native rows and groups each tool call with its
// result so a reduction never splits them, omitting tool output and keeping
// an excerpt of the newest message as rules say.
func newIncomingHistory(ctx context.Context, items json.RawMessage, rules harnesscompaction.HandoffRules) (*incomingHistory, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(items, &rows); err != nil {
		return nil, err
	}
	h := &incomingHistory{rows: rows, excerpt: rules.ExcerptNewest}
	if len(rows) == 0 {
		return h, nil
	}
	// Only matched calls/results span a group. An interrupted call with no
	// result must not bind every later turn into one untrimmable group.
	calls := map[string]int{}
	spans := make([]int, len(rows)+1)
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(row, &entry); err != nil {
			return nil, err
		}
		var links toolLinks
		if omitToolOutput(entry, &links) && rules.OmitToolOutput {
			var err error
			rows[i], err = json.Marshal(entry)
			if err != nil {
				return nil, err
			}
			h.omittedOutput = true
		}
		for _, id := range links.calls {
			if id != "" {
				calls[id] = i
			}
		}
		for _, id := range links.results {
			if start, ok := calls[id]; ok {
				spans[start+1]++
				spans[i+1]--
				delete(calls, id)
			}
		}
	}
	starts := []int{0}
	open := 0
	for i := 1; i < len(rows); i++ {
		open += spans[i]
		if open == 0 {
			starts = append(starts, i)
		}
	}
	h.starts = starts
	h.newestRole, h.newestText = lastMessageText(rows[len(rows)-1])
	return h, nil
}

// fit renders the largest newest suffix of whole groups that fits, then an
// excerpt of the newest message.
func (h *incomingHistory) fit(ctx context.Context, render renderHistory) (string, string, error) {
	if h.group >= len(h.starts) {
		return h.fitExcerpt(ctx, render)
	}
	try := func(group int) (string, string, error) {
		h.group = group
		if group == len(h.starts) {
			return h.fitExcerpt(ctx, render)
		}
		candidate, err := json.Marshal(h.rows[h.starts[group]:])
		if err != nil {
			return "", "", err
		}
		return render(candidate)
	}
	input, method, err := try(h.group)
	if err == nil && h.group == 0 && !h.omittedOutput {
		// This is the original rejected input. If the local check cannot
		// detect that overflow, halve it before the next receiver run.
		h.reject()
		return h.fit(ctx, render)
	}
	if !handoffTooLarge(err) {
		return input, method, err
	}
	return fittingSuffix(ctx, h.group+1, len(h.starts), try)
}

// hasHistory reports whether any of the history is still delivered.
func (h *incomingHistory) hasHistory() bool {
	return h.group < len(h.starts) || h.excerptStart < len(h.newestText)
}

// reject shrinks the next candidate after the receiver rejected this one.
func (h *incomingHistory) reject() {
	if h.group < len(h.starts) {
		// A successful native delivery starts the user's turn. Keep the
		// newest half after a rejection and stop at the first acceptance.
		remaining := len(h.starts) - h.group
		h.group += max(1, remaining/2)
		return
	}
	// A single message still overflows. Shorten its labelled excerpt on
	// complete character boundaries after each actual rejection.
	remaining := h.newestText[h.excerptStart:]
	skip := (utf8.RuneCountInString(remaining) + 1) / 2
	for i := range remaining {
		if skip == 0 {
			h.excerptStart += i
			return
		}
		skip--
	}
	h.excerptStart = len(h.newestText)
}

// lastMessageText returns the role and text of a native or portable message.
func lastMessageText(row json.RawMessage) (string, string) {
	var msg struct {
		Kind, Text string
		Role       string
		Content    json.RawMessage
		Message    json.RawMessage
	}
	_ = json.Unmarshal(row, &msg)
	if msg.Kind == "user" || msg.Kind == "assistant" {
		return msg.Kind, msg.Text
	}
	if msg.Message != nil {
		_ = json.Unmarshal(msg.Message, &msg)
	}
	var text string
	if json.Unmarshal(msg.Content, &text) != nil {
		var blocks []struct{ Type, Text string }
		var bld strings.Builder
		_ = json.Unmarshal(msg.Content, &blocks)
		for _, b := range blocks {
			if b.Type == "text" || b.Type == "input_text" || b.Type == "output_text" {
				bld.WriteString(b.Text)
			}
		}
		text = bld.String()
	}
	return msg.Role, text
}

// fitExcerpt renders the longest suffix of the newest message that fits, or
// no history when the rules keep no excerpt.
func (h *incomingHistory) fitExcerpt(ctx context.Context, render renderHistory) (string, string, error) {
	text := h.newestText
	if !h.excerpt {
		h.excerptStart = len(text)
		return render(nil)
	}
	try := func(start int) (string, string, error) {
		for start < len(text) && !utf8.RuneStart(text[start]) {
			start++
		}
		h.excerptStart = start
		if start == len(text) {
			return render(nil)
		}
		item, err := json.Marshal([]map[string]string{{"type": "history_excerpt", "role": h.newestRole, "text": text[start:]}})
		if err != nil {
			return "", "", err
		}
		return render(item)
	}
	input, method, err := try(h.excerptStart)
	if !handoffTooLarge(err) || h.excerptStart == len(text) {
		return input, method, err
	}
	return fittingSuffix(ctx, h.excerptStart+1, len(text), try)
}

// fittingSuffix binary-searches the smallest start that fits. Indices are
// ordered oldest to newest. The final render commits the staged prefix
// matching the returned prompt, even if the last probe did not fit.
func fittingSuffix(ctx context.Context, lo, hi int, try func(int) (string, string, error)) (string, string, error) {
	for lo < hi {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		mid := lo + (hi-lo)/2
		_, _, err := try(mid)
		switch {
		case err == nil:
			hi = mid
		case handoffTooLarge(err):
			lo = mid + 1
		default:
			return "", "", err
		}
	}
	return try(lo)
}

// compactLargest returns the archived receiver session that actually compacted
// the candidate. Every probe starts from the same receiver checkpoint.
func (h *incomingHistory) compactLargest(ctx context.Context, original json.RawMessage, probe func(json.RawMessage) (string, error)) (string, error) {
	if err := ctx.Err(); err != nil || len(h.starts) == 0 {
		return "", err
	}
	if winner, err := probe(original); !handoffTooLarge(err) {
		return winner, err
	}
	groups := len(h.starts)
	tryGroups := func(keep int) (string, error) {
		items, err := json.Marshal(h.rows[h.starts[groups-keep]:])
		if err != nil {
			return "", err
		}
		return probe(items)
	}
	if h.omittedOutput {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if winner, err := tryGroups(groups); !handoffTooLarge(err) {
			return winner, err
		}
	}
	winner, err := largestCompactedSuffix(ctx, groups-1, tryGroups)
	if err != nil || winner != "" {
		return winner, err
	}
	// If even the newest complete group is oversized, retain the longest
	// labelled suffix of its last text message on Unicode character boundaries.
	text := []rune(h.newestText)
	return largestCompactedSuffix(ctx, len(text), func(keep int) (string, error) {
		items, err := json.Marshal([]map[string]string{{"type": "history_excerpt", "role": h.newestRole, "text": string(text[len(text)-keep:])}})
		if err != nil {
			return "", err
		}
		return probe(items)
	})
}

// largestCompactedSuffix binary-searches the most entries a probe accepts.
// The search key is the number retained, so a successful probe moves the
// lower bound up. Keep its native result to avoid paying for the winner twice.
func largestCompactedSuffix(ctx context.Context, maxKeep int, try func(int) (string, error)) (string, error) {
	var best string
	for lo, hi := 1, maxKeep; lo <= hi; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		mid := lo + (hi-lo)/2
		session, err := try(mid)
		switch {
		case err == nil:
			best, lo = session, mid+1
		case handoffTooLarge(err):
			hi = mid - 1
		default:
			return "", err
		}
	}
	return best, ctx.Err()
}
