package storage

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// searchStore is the Store's transcript search.
type searchStore struct{ *Store }

// searchPage is one page of a transcript search: the phrase, the page's
// bounds, and the hits found so far, newest first.
type searchPage struct {
	phrase       searchPhrase
	limit        int
	before, maxT int64
	hits         []service.SearchHit
}

// SearchTranscript returns the chat's newest matches for text, at most limit.
func (s searchStore) SearchTranscript(ctx context.Context, id service.ID, text string, limit int) ([]service.SearchHit, error) {
	return s.SearchTranscriptPage(ctx, id, text, limit, 0)
}

// SearchTranscriptPage returns matches newest first. A positive `before`
// continues a previous page: only matches starting below that sequence.
func (s searchStore) SearchTranscriptPage(ctx context.Context, id service.ID, text string, limit int, before int64) ([]service.SearchHit, error) {
	return s.searchTranscript(ctx, id, text, limit, before, 0)
}

// SearchTranscriptUntil returns matches newest first, recorded at or before
// maxT (Unix milliseconds) when maxT is positive. Cross-chat search pages by
// time, since sequences are per chat.
func (s searchStore) SearchTranscriptUntil(ctx context.Context, id service.ID, text string, limit int, maxT int64) ([]service.SearchHit, error) {
	return s.searchTranscript(ctx, id, text, limit, 0, maxT)
}

// searchTranscript searches the chat's active branch for text, newest turns
// first, returning at most limit hits (30 by default, at most 100), before
// sequence before and at or before time maxT when they are positive. At most
// two searches run at once.
func (s searchStore) searchTranscript(ctx context.Context, id service.ID, text string, limit int, before, maxT int64) ([]service.SearchHit, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return []service.SearchHit{}, nil
	}
	if len(text) > 4096 {
		return nil, fmt.Errorf("search query exceeds 4096 bytes")
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}

	q := searchPage{phrase: newSearchPhrase(text), limit: limit, before: before, maxT: maxT, hits: []service.SearchHit{}}
	select {
	case s.searchSlots <- struct{}{}:
		defer func() { <-s.searchSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	if len(q.phrase) == 0 {
		return q.hits, nil
	}
	segments, err := branchSegments(ctx, s.db, branch, last)
	if err != nil {
		return nil, err
	}
	for _, seg := range segments {
		if err := q.scanBranch(ctx, s.db, seg); err != nil {
			return nil, err
		}
		if len(q.hits) == limit {
			break
		}
	}
	return q.hits, nil
}

// Read the newest turns first so a full page can stop early. Within a turn,
// read in sequence order to join streamed text across event boundaries.
func (q *searchPage) scanBranch(ctx context.Context, db *sql.DB, seg branchSegment) error {
	through := seg.through
	if q.before > 0 {
		through = min(through, q.before-1)
	}
	var first, last sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT
 (SELECT turn_ordinal FROM events WHERE branch_id=?1 AND seq<=?2 ORDER BY seq LIMIT 1),
 (SELECT turn_ordinal FROM events WHERE branch_id=?1 AND seq<=?2 ORDER BY seq DESC LIMIT 1)`, seg.id, through).Scan(&first, &last)
	if err != nil || !last.Valid {
		return err
	}
	const turnsPerBatch = 16
	for hi := last.Int64; hi >= first.Int64 && len(q.hits) < q.limit; {
		lo := max(first.Int64, hi-turnsPerBatch+1)
		if err := q.scanTurns(ctx, db, seg, lo, hi); err != nil {
			return err
		}
		hi = lo - 1
	}
	return nil
}

// scanTurns searches the turns lo through hi of the segment, joining each
// streamed message's text across its events.
func (q *searchPage) scanTurns(ctx context.Context, db *sql.DB, seg branchSegment, lo, hi int64) error {
	rows, err := db.QueryContext(ctx, chat.SearchEventsSQL, seg.id, lo, hi, seg.through)
	if err != nil {
		return err
	}
	defer rows.Close()
	var pending pendingText
	emit := func(p pendingText) error {
		first := p.Parts[0]
		return q.consider(ctx, first, p.Parts[len(p.Parts)-1].Seq, p.TurnID, p.Kind, partsText(p.Parts))
	}
	for rows.Next() {
		var seq, t int64
		var turn, kind, group, text string
		if err := rows.Scan(&seq, &t, &turn, &kind, &group, &text); err != nil {
			return err
		}
		switch kind {
		case "assistant_text", "thinking":
			if err := pending.appendText(seq, t, turn, kind, group, text, emit); err != nil {
				return err
			}
			continue
		case "user", "tool_use_start", "tool_use_end", "complete", "error", "collaboration", "interaction_request":
			if err := pending.flush(false, emit); err != nil {
				return err
			}
		}
		if err := q.consider(ctx, textPart{Seq: seq, T: t}, seq, turn, kind, text); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return pending.flush(false, emit)
}

// consider adds a hit when the text of events first through end matches
// within the page's bounds, replacing an older copy of the same excerpt in
// the turn.
func (q *searchPage) consider(ctx context.Context, first textPart, end int64, turn, kind, text string) error {
	start, t := first.Seq, first.T
	if text == "" || (q.before > 0 && start >= q.before) || (q.maxT > 0 && t > q.maxT) {
		return nil
	}
	marked, err := q.phrase.snippet(ctx, text)
	if err != nil || marked == "" {
		return err
	}
	id := strconv.FormatInt(start, 10)
	if turn == "" {
		turn = "legacy-" + id
	}
	if first.Offset != 0 {
		id += "-" + strconv.Itoa(first.Offset)
	}
	snippet, spans := service.SearchSnippet(marked)
	h := service.SearchHit{TurnID: turn, ItemID: id, StartSeq: start, EndSeq: end, T: t, Kind: kind, Text: snippet, Highlights: spans}
	// Overlapping text chunks can produce the same excerpt. Keep its newest occurrence.
	for i, old := range q.hits {
		if old.TurnID == turn && old.Text == snippet {
			if old.StartSeq >= start {
				return nil
			}
			q.hits = slices.Delete(q.hits, i, i+1)
			break
		}
	}
	i := 0
	for i < len(q.hits) && q.hits[i].StartSeq > start {
		i++
	}
	if i < q.limit {
		q.hits = slices.Insert(q.hits, i, h)
		q.hits = q.hits[:min(len(q.hits), q.limit)]
	}
	return nil
}
