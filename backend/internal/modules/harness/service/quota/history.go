package quota

import (
	"context"
	"sort"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// QuotaReading is one entry of the reading history, harness.QuotaReading. It
// lives in the module root because storage writes it.
type QuotaReading = harness.QuotaReading

// HistoryRepository keeps every reading. A Repository that implements it
// gives the service a history.
type HistoryRepository interface {
	// AppendHistory adds readings to the end of the history.
	AppendHistory(ctx context.Context, readings []QuotaReading) error
	// ScanHistory visits every reading measured in [from, to].
	ScanHistory(ctx context.Context, from, to int64, visit func(QuotaReading)) error
}

// HistoryQuery selects readings measured in [From, To], in Unix
// milliseconds, by default over the last 30 days. With a RunID it selects the
// readings known when that run started and ended instead of the timeline.
type HistoryQuery struct {
	Provider  string
	AccountID string
	RunID     string
	From      int64
	To        int64
	Limit     int
	Cursor    string
}

// HistoryPage is one page of readings, newest first.
type HistoryPage struct {
	Readings   []QuotaReading `json:"readings"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

// AccountFilter reports whether the caller may see a provider account.
type AccountFilter func(provider, accountID string) (bool, error)

// normalized returns the query with its defaults and the offset its cursor
// stands for, or an error for a window or cursor that means nothing.
func (q HistoryQuery) normalized(now time.Time) (HistoryQuery, int, error) {
	if q.To <= 0 {
		q.To = now.UnixMilli()
	}
	if q.From <= 0 {
		q.From = time.UnixMilli(q.To).UTC().AddDate(0, 0, -30).UnixMilli()
	}
	if q.Limit <= 0 {
		q.Limit = defaultHistoryLimit
	}
	q.Limit = min(q.Limit, maxHistoryLimit)
	offset := 0
	if q.Cursor != "" {
		parsed, err := strconv.Atoi(q.Cursor)
		if err != nil || parsed < 0 {
			return q, 0, ErrInvalidHistoryQuery
		}
		offset = parsed
	}
	if q.From > q.To {
		return q, 0, ErrInvalidHistoryQuery
	}
	return q, offset, nil
}

// matches reports whether the query asks for reading.
func (q HistoryQuery) matches(reading QuotaReading) bool {
	return reading.RunID == q.RunID &&
		(q.Provider == "" || reading.Provider == q.Provider) &&
		(q.AccountID == "" || reading.AccountID == q.AccountID)
}

// page returns the readings of the query the filter allows, newest first. The
// cursor counts the readings already returned.
func (q HistoryQuery) page(ctx context.Context, history HistoryRepository, offset int, allowed AccountFilter) (HistoryPage, error) {
	page := HistoryPage{Readings: []QuotaReading{}}
	var matched []QuotaReading
	from := q.From
	if q.RunID != "" {
		// The reading known when a run started can be older than any window.
		from = 0
	}
	err := history.ScanHistory(ctx, from, q.To, func(reading QuotaReading) {
		if q.matches(reading) {
			matched = append(matched, reading)
		}
	})
	if err != nil {
		return page, err
	}
	visible := map[accountKey]bool{}
	kept := matched[:0]
	for _, reading := range matched {
		key := accountKey{provider: reading.Provider, account: reading.AccountID}
		show, known := visible[key]
		if !known {
			if show, err = allowed(reading.Provider, reading.AccountID); err != nil {
				return page, err
			}
			visible[key] = show
		}
		if show {
			kept = append(kept, reading)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].MeasuredAt > kept[j].MeasuredAt })
	if offset >= len(kept) {
		return page, nil
	}
	end := min(offset+q.Limit, len(kept))
	page.Readings = kept[offset:end]
	if end < len(kept) {
		page.NextCursor = strconv.Itoa(end)
	}
	return page, nil
}
