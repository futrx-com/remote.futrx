package service

import (
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// notificationSummaryFilter removes a private trailer before text reaches the
// event log or live clients. pending holds only a possible marker prefix.
type notificationSummaryFilter struct {
	pending string
	summary string
	inside  bool
	closed  bool
}

// text returns the visible part of a streamed chunk and keeps the rest.
func (f *notificationSummaryFilter) text(chunk string) string {
	var visible strings.Builder
	f.pending += chunk
	for f.pending != "" {
		marker := run.NotificationSummaryOpen
		if f.inside {
			marker = run.NotificationSummaryClose
		}
		if at := strings.Index(f.pending, marker); at >= 0 {
			if f.inside {
				f.appendSummary(f.pending[:at])
				f.closed = true
			} else {
				visible.WriteString(f.pending[:at])
			}
			f.pending = f.pending[at+len(marker):]
			f.inside = !f.inside
			continue
		}
		keep := markerSuffixLength(f.pending, marker)
		part := f.pending[:len(f.pending)-keep]
		if f.inside {
			f.appendSummary(part)
		} else {
			visible.WriteString(part)
		}
		f.pending = f.pending[len(f.pending)-keep:]
		break
	}
	return visible.String()
}

// appendSummary adds to the summary up to its byte limit.
func (f *notificationSummaryFilter) appendSummary(part string) {
	if len(f.summary) >= run.MaxNotificationSummaryBytes {
		return
	}
	f.summary += part
	if len(f.summary) > run.MaxNotificationSummaryBytes {
		f.summary = f.summary[:run.MaxNotificationSummaryBytes]
	}
}

// finish returns the visible text still held back and the summary, with
// its whitespace collapsed and any split character dropped.
func (f *notificationSummaryFilter) finish() (visible, summary string) {
	// A partial opening marker or an unclosed summary is private too.
	if !f.inside && f.pending != "" && !strings.HasPrefix(run.NotificationSummaryOpen, f.pending) {
		visible = f.pending
	}
	if f.closed {
		summary = strings.Join(strings.Fields(f.summary), " ")
		for !utf8.ValidString(summary) {
			summary = summary[:len(summary)-1]
		}
	}
	f.pending = ""
	return visible, summary
}

// stripNotificationSummary removes the private trailer from one complete
// message. Subagent replies arrive whole instead of as streaming deltas, so
// they can be filtered in a single pass.
func stripNotificationSummary(message string) string {
	var filter notificationSummaryFilter
	visible := filter.text(message)
	last, _ := filter.finish()
	return visible + last
}

// markerSuffixLength is the length of the longest end of text that could
// begin marker.
func markerSuffixLength(text, marker string) int {
	limit := min(len(text), len(marker)-1)
	for n := limit; n > 0; n-- {
		if strings.HasSuffix(text, marker[:n]) {
			return n
		}
	}
	return 0
}
