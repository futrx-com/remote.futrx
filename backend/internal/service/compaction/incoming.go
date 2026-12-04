package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func handoffTooLarge(err error) bool {
	return errors.Is(err, harness.ErrContextLimit) || errors.Is(err, harness.ErrPromptTransportLimit)
}

// incomingHistory belongs to one handoff. Retain the reduced rows across native
// rejections so a retry only needs to marshal the remaining suffix.
type incomingHistory struct {
	rows          []json.RawMessage
	starts        []int
	group         int
	omittedOutput bool
	excerptStart  int
	newestText    string
	newestRole    string
}

func newIncomingHistory(ctx context.Context, items json.RawMessage) (*incomingHistory, error) {
	var rows []json.RawMessage
	if err := json.Unmarshal(items, &rows); err != nil {
		return nil, err
	}
	h := &incomingHistory{rows: rows}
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
		if omitToolOutput(entry, &links) {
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

type renderHistory func(json.RawMessage) (string, string, error)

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

func (h *incomingHistory) hasHistory() bool {
	return h.group < len(h.starts) || h.excerptStart < len(h.newestText)
}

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

func lastMessageText(row json.RawMessage) (string, string) {
	var msg struct {
		Role    string
		Content json.RawMessage
		Message json.RawMessage
	}
	_ = json.Unmarshal(row, &msg)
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

func (h *incomingHistory) fitExcerpt(ctx context.Context, render renderHistory) (string, string, error) {
	text := h.newestText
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

// Indices are ordered oldest to newest. The final render commits the staged
// prefix matching the returned prompt, even if the last probe did not fit.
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
