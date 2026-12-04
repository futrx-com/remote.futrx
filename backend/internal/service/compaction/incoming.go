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

// Full history has already failed locally or been rejected by the receiver.
// Retain every call with a placeholder result, then keep the longest suffix
// of complete tool groups that fits. All probes are local prompt renders.
func fitIncoming(ctx context.Context, items json.RawMessage, render func(json.RawMessage) (string, string, error)) (string, string, error) {
	input, method, err := render(nil)
	if err != nil {
		return "", "", err
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(items, &rows); err != nil {
		return "", "", err
	}
	if len(rows) == 0 {
		return input, method, nil
	}
	// Only matched calls/results span a group. An interrupted call with no
	// result must not bind every later turn into one untrimmable group.
	calls := map[string]int{}
	spans := make([]int, len(rows)+1)
	changed := false
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		var entry map[string]json.RawMessage
		if err := json.Unmarshal(row, &entry); err != nil {
			return "", "", err
		}
		var links toolLinks
		if omitToolOutput(entry, &links) {
			var err error
			rows[i], err = json.Marshal(entry)
			if err != nil {
				return "", "", err
			}
			changed = true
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
	try := func(start int) (string, string, error) {
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		candidate, err := json.Marshal(rows[start:])
		if err != nil {
			return "", "", err
		}
		return render(candidate)
	}
	if changed {
		input, method, err := try(0)
		if !handoffTooLarge(err) {
			return input, method, err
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
	// Probe suffixes by complete group, then render the winner once more to
	// set the receiver's staged prefix to the chosen input.
	return fittingSuffix(ctx, 1, len(starts), func(group int) (string, string, error) {
		if group == len(starts) {
			// The newest group alone exceeds the window. Keep the newest
			// message's text as a labelled excerpt where possible.
			return fitLastText(ctx, rows[len(rows)-1], render)
		}
		return try(starts[group])
	})
}

func fitLastText(ctx context.Context, row json.RawMessage, render func(json.RawMessage) (string, string, error)) (string, string, error) {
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
	return fittingSuffix(ctx, 0, len(text), func(start int) (string, string, error) {
		for start < len(text) && !utf8.RuneStart(text[start]) {
			start++
		}
		if start == len(text) {
			return render(nil)
		}
		item, err := json.Marshal([]map[string]string{{"type": "history_excerpt", "role": msg.Role, "text": text[start:]}})
		if err != nil {
			return "", "", err
		}
		return render(item)
	})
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
