package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
)

// transcriptStore is the Store's transcript pages, read through the event
// grouping index.
type transcriptStore struct{ *Store }

// transcriptItemHeader is a transcript item as its first event indexes it,
// before its events are read.
type transcriptItemHeader struct {
	item           transcriptItem
	key, eventType string
	mode           transcriptItemMode
}

// ReadTranscriptPage returns a page of the chat's turns, newest first up to
// the turn limit and byte budget: before q.BeforeSeq, or ending q.NewerTurns
// turns after the one holding q.AnchorSeq.
func (s transcriptStore) ReadTranscriptPage(ctx context.Context, id chat.ID, q chat.TranscriptPageQuery) (chat.TranscriptPage, error) {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return chat.TranscriptPage{}, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = chat.DefaultTranscriptTurnLimit
	}
	if limit > chat.MaxTranscriptTurnLimit {
		limit = chat.MaxTranscriptTurnLimit
	}
	budget := q.ByteLimit
	if budget <= 0 {
		budget = chat.DefaultTranscriptByteLimit
	}
	if budget > chat.MaxTranscriptByteLimit {
		budget = chat.MaxTranscriptByteLimit
	}
	before := q.BeforeSeq
	if before <= 0 {
		before = math.MaxInt64
	}
	segments, err := branchSegments(ctx, s.db, branch, last)
	if err != nil {
		return chat.TranscriptPage{}, err
	}
	var newerFrom int64
	if q.NewerTurns > 0 {
		newerFrom, err = s.newerTurnBoundary(ctx, segments, q.AnchorSeq, min(q.NewerTurns, chat.MaxTranscriptTurnLimit))
		if err != nil {
			return chat.TranscriptPage{}, err
		}
		before = math.MaxInt64
		if newerFrom > 0 {
			before = newerFrom
		}
	}
	buffer := newTranscriptPageBuffer(limit, budget)
	for _, seg := range segments {
		cursor := before
		stop := false
		for !stop {
			headers, err := s.readTranscriptHeaders(ctx, seg, cursor)
			if err != nil {
				return chat.TranscriptPage{}, err
			}
			for _, h := range headers {
				item := h.item
				if _, known := buffer.turns[item.turnOrdinal]; !known && len(buffer.turns) == buffer.turnLimit {
					buffer.hasMore = true
					stop = true
					break
				}
				item, err = s.readTranscriptItem(ctx, seg, h)
				if err != nil {
					return chat.TranscriptPage{}, err
				}
				added := buffer.appendItem(item)
				if !added {
					stop = true
					break
				}
			}
			if stop || len(headers) < 64 {
				break
			}
			cursor = headers[len(headers)-1].item.startSeq
		}
		if stop {
			break
		}
	}
	page := buffer.page(last)
	page.NewerFrom = newerFrom
	return page, nil
}

// newerTurnBoundary returns where the turn n+1 turns after the one holding
// anchor begins, or zero when the transcript ends sooner. Sequences grow
// across a fork's lineage, so each segment's turn starts merge in order.
func (s transcriptStore) newerTurnBoundary(ctx context.Context, segments []branchSegment, anchor int64, n int) (int64, error) {
	var starts []int64
	for _, seg := range segments {
		rows, err := s.db.QueryContext(ctx, `SELECT seq FROM events WHERE branch_id=? AND seq=turn_start_seq AND seq>? AND seq<=?
                ORDER BY seq LIMIT ?`, seg.id, anchor, seg.through, n+1)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var seq int64
			if err = rows.Scan(&seq); err != nil {
				rows.Close()
				return 0, err
			}
			starts = append(starts, seq)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return 0, err
		}
	}
	slices.Sort(starts)
	starts = slices.Compact(starts)
	if len(starts) <= n {
		return 0, nil
	}
	return starts[n], nil
}

// Read and close a bounded header cursor before fetching any item payloads.
// This keeps concurrent page readers from exhausting the connection pool.
func (s transcriptStore) readTranscriptHeaders(ctx context.Context, seg branchSegment, before int64) ([]transcriptItemHeader, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT turn_ordinal,turn_key,turn_start_seq,seq,item_key,item_mode,event_type
                FROM events WHERE branch_id=? AND visible=1 AND item_start_seq<? AND seq<=? AND seq=item_start_seq
                ORDER BY item_start_seq DESC,seq DESC LIMIT 64`, seg.id, before, seg.through)
	if err != nil {
		return nil, err
	}
	headers := make([]transcriptItemHeader, 0, 64)
	for rows.Next() {
		var h transcriptItemHeader
		if err = rows.Scan(&h.item.turnOrdinal, &h.item.turnID, &h.item.turnStart, &h.item.startSeq, &h.key, &h.mode, &h.eventType); err != nil {
			rows.Close()
			return nil, err
		}
		headers = append(headers, h)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return headers, nil
}

// readTranscriptItem reads the events an item shows: its single event, or the
// latest event of each type that makes up a replaced or appended item.
func (s transcriptStore) readTranscriptItem(ctx context.Context, seg branchSegment, h transcriptItemHeader) (transcriptItem, error) {
	item, key, mode, eventType := h.item, h.key, h.mode, h.eventType
	var seqs []int64
	if mode == chat.TranscriptItemSingle {
		seqs = []int64{item.startSeq}
	} else {
		types := []string{eventType}
		if mode == chat.TranscriptItemAppend {
			if eventType == "tool_use_start" || eventType == "tool_use_end" {
				types = []string{"tool_use_start", "tool_use_end"}
			} else {
				types = []string{"interaction_request", "interaction_resolved"}
			}
		}
		for _, typ := range types {
			var seq int64
			err := s.db.QueryRowContext(ctx, `SELECT seq FROM events WHERE branch_id=? AND turn_ordinal=? AND item_key=? AND event_type=? AND seq<=? ORDER BY seq DESC LIMIT 1`, seg.id, item.turnOrdinal, key, typ, seg.through).Scan(&seq)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return item, err
			}
			seqs = append(seqs, seq)
		}
	}
	for _, seq := range seqs {
		ev, err := s.readDisplayEvent(ctx, seg.id, seq)
		if err != nil {
			return item, err
		}
		if seq > item.endSeq {
			item.endSeq = seq
		}
		if mode == chat.TranscriptItemReplace {
			ev.Seq = item.startSeq
		}
		item.payload = append(item.payload, ev)
	}
	raw, err := json.Marshal(item.payload)
	if err != nil {
		return item, err
	}
	item.payloadBytes = len(raw)
	return item, nil
}

// ScanTurnMetrics visits timing and accounting events for one retained turn.
// Use the sparse start index to locate it, then only scan that ordinal. Never
// retrieve assistant, tool or native content to count events during polling.
func (s transcriptStore) ScanTurnMetrics(ctx context.Context, id chat.ID, turnID string, visit func(chat.Event)) (int64, error) {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return 0, err
	}
	segments, err := branchSegments(ctx, s.db, branch, last)
	if err != nil {
		return 0, err
	}
	for _, seg := range segments {
		var ordinal int64
		var key string
		err = s.db.QueryRowContext(ctx, `SELECT turn_ordinal,turn_key FROM events
            WHERE branch_id=? AND seq=turn_start_seq AND seq<=? AND (?='' OR turn_key=?)
            ORDER BY seq DESC LIMIT 1`, seg.id, seg.through, turnID, turnID).Scan(&ordinal, &key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		rows, err := s.db.QueryContext(ctx, `SELECT seq,t,event_type,
            CASE WHEN event_type IN ('user','session','usage_update','usage_component','complete','error','turn_status')
                 THEN payload_json END,
            CASE WHEN event_type='tool_use_end' THEN coalesce(json_extract(payload_json,'$.isError'),0) ELSE 0 END,
            CASE WHEN event_type IN ('tool_use_start','tool_use_end','interaction_request','interaction_resolved')
                 THEN coalesce(json_extract(payload_json,'$.id'),json_extract(payload_json,'$.interactionId'),'') ELSE '' END,
            CASE WHEN event_type='interaction_request' THEN coalesce(json_extract(payload_json,'$.status'),'') ELSE '' END
            FROM events WHERE branch_id=? AND turn_ordinal=? AND seq<=? ORDER BY seq`, seg.id, ordinal, seg.through)
		if err != nil {
			return 0, err
		}
		defer rows.Close()
		for rows.Next() {
			var e chat.Event
			var data []byte
			if err := rows.Scan(&e.Seq, &e.T, &e.Type, &data, &e.IsError, &e.ID, &e.Status); err != nil {
				return 0, err
			}
			if len(data) > 0 {
				if err := json.Unmarshal(data, &e); err != nil {
					return 0, err
				}
			}
			e.TurnID = key
			visit(e)
		}
		return last, rows.Err()
	}
	return last, chat.ErrTurnNotFound
}
