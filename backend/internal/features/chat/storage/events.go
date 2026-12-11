package storage

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// eventStore is the Store's event log: reading a branch's events, appending
// new, copied, and streamed events, and reading transcript windows.
type eventStore struct{ *Store }

// readEventsRange returns the replayable events of branch's lineage after
// sequence after and through sequence through, oldest first.
func readEventsRange(ctx context.Context, q sqlQuerier, branch string, after, through int64) ([]service.Event, error) {
	segments, err := branchSegments(ctx, q, branch, through)
	if err != nil {
		return nil, err
	}
	out := []service.Event{}
	for i := len(segments) - 1; i >= 0; i-- {
		seg := segments[i]
		rows, err := q.QueryContext(ctx, `SELECT seq,payload_json FROM events WHERE branch_id=? AND seq>? AND seq<=? AND `+chat.ReplayableEventSQL+` ORDER BY seq`, seg.id, after, seg.through)
		if err != nil {
			return nil, err
		}
		events, err := decodeEventRows(rows)
		rows.Close()
		if err != nil {
			return nil, err
		}
		out = append(out, events...)
	}
	return out, nil
}

// decodeEventRows decodes rows of sequence and payload into events, setting
// each event's sequence and normalizing its session fields.
func decodeEventRows(rows *sql.Rows) ([]service.Event, error) {
	out := []service.Event{}
	for rows.Next() {
		var seq int64
		var raw []byte
		if err := rows.Scan(&seq, &raw); err != nil {
			return nil, err
		}
		var ev service.Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			return nil, fmt.Errorf("decode authoritative event %d: %w", seq, err)
		}
		ev.Seq = seq
		ev.NormalizeSession()
		out = append(out, ev)
	}
	return out, rows.Err()
}

// ReadEvents returns every replayable event of the chat's active branch,
// including the ones it inherits.
func (s eventStore) ReadEvents(ctx context.Context, id service.ID) ([]service.Event, error) {
	return s.ReadEventsAfter(ctx, id, 0)
}

// ReadEventsAfter returns the replayable events of the chat's active branch
// after sequence after.
func (s eventStore) ReadEventsAfter(ctx context.Context, id service.ID, after int64) ([]service.Event, error) {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	return readEventsRange(ctx, s.db, branch, after, last)
}

// ScanEvents calls visit for every event of the chat's active branch,
// checkpoints included, reading pages of 256 so no connection is held while
// visit runs. It returns the context's error.
func (s eventStore) ScanEvents(ctx context.Context, id service.ID, visit func(service.Event)) error {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return err
	}
	// Bounded range pages keep the connection free while the caller processes
	// each event; a stable captured branch/tail makes concurrent appends harmless.
	segments, err := branchSegments(ctx, s.db, branch, last)
	if err != nil {
		return err
	}
	for i := len(segments) - 1; i >= 0; i-- {
		seg := segments[i]
		var after int64
		for after < seg.through {
			rows, err := s.db.QueryContext(ctx, `SELECT seq,payload_json FROM events WHERE branch_id=? AND seq>? AND seq<=? ORDER BY seq LIMIT 256`, seg.id, after, seg.through)
			if err != nil {
				return err
			}
			events, err := decodeEventRows(rows)
			rows.Close()
			if err != nil {
				return err
			}
			if len(events) == 0 {
				break
			}
			for _, ev := range events {
				visit(ev)
				after = ev.Seq
			}
		}
	}
	return ctx.Err()
}

// ReadEventsPage returns up to q.Limit replayable events (200 by default, at
// most 1000) before q.BeforeSeq, oldest first, with the cursor of the page
// before.
func (s eventStore) ReadEventsPage(ctx context.Context, id service.ID, q service.EventPageQuery) (service.EventPage, error) {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return service.EventPage{}, err
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	before := q.BeforeSeq
	if before <= 0 {
		before = math.MaxInt64
	}
	segments, err := branchSegments(ctx, s.db, branch, last)
	if err != nil {
		return service.EventPage{}, err
	}
	events := []service.Event{}
	for _, seg := range segments {
		rows, err := s.db.QueryContext(ctx, `SELECT seq,payload_json FROM events WHERE branch_id=? AND seq<=? AND seq<? AND `+chat.ReplayableEventSQL+` ORDER BY seq DESC LIMIT ?`, seg.id, seg.through, before, limit+1-len(events))
		if err != nil {
			return service.EventPage{}, err
		}
		batch, err := decodeEventRows(rows)
		rows.Close()
		if err != nil {
			return service.EventPage{}, err
		}
		events = append(events, batch...)
		if len(events) > limit {
			break
		}
	}
	more := len(events) > limit
	if more {
		events = events[:limit]
	}
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
	var next int64
	if more {
		next = events[0].Seq
	}
	return service.EventPage{Events: events, LastSeq: last, HasMore: more, NextBefore: next}, nil
}

// AppendEvent appends ev to the chat's active branch and returns it with its
// sequence. A user, complete, or error event also moves the chat's last-
// message time.
func (s eventStore) AppendEvent(ctx context.Context, id service.ID, ev service.Event) (service.Event, error) {
	events := []service.Event{ev}
	err := s.append(ctx, id, events, true)
	return events[0], err
}

// AppendCopiedEvent appends an event copied from other history to the chat's
// active branch without moving its last-message time.
func (s eventStore) AppendCopiedEvent(ctx context.Context, id service.ID, ev service.Event) (service.Event, error) {
	events := []service.Event{ev}
	err := s.append(ctx, id, events, false)
	return events[0], err
}

// AppendStreamEvents appends a run's streamed events to the chat's active
// branch in one transaction, without moving its last-message time.
func (s eventStore) AppendStreamEvents(ctx context.Context, id service.ID, events []service.Event) error {
	return s.append(ctx, id, events, false)
}

// ReadTranscriptEventWindow returns the events of the last limit turns (20 by
// default, at most 100) that start before sequence before, or before the end
// when before is zero.
func (s eventStore) ReadTranscriptEventWindow(ctx context.Context, id service.ID, before int64, limit int) (service.TranscriptEventWindow, error) {
	branch, last, err := activeBranch(ctx, s.db, id)
	if err != nil {
		return service.TranscriptEventWindow{}, err
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	cutoff := last
	if before > 0 && before-1 < cutoff {
		cutoff = before - 1
	}
	rows, err := s.db.QueryContext(ctx, chat.LineageSQL+`SELECT e.seq FROM lineage l JOIN events e ON e.branch_id=l.id WHERE e.seq=e.turn_start_seq AND e.seq<=l.max_seq ORDER BY e.seq DESC LIMIT ?`, branch, cutoff, limit+1)
	if err != nil {
		return service.TranscriptEventWindow{}, err
	}
	var start int64
	for rows.Next() {
		if err = rows.Scan(&start); err != nil {
			rows.Close()
			return service.TranscriptEventWindow{}, err
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return service.TranscriptEventWindow{}, err
	}
	events, err := readEventsRange(ctx, s.db, branch, start-1, cutoff)
	return service.TranscriptEventWindow{Events: events, LastSeq: last}, err
}

// append writes events to the chat's active branch in one transaction under
// the writer lock, timing each event that has no time. With touch, a user,
// complete, or error event moves the chat's last-message time.
func (s eventStore) append(ctx context.Context, id service.ID, events []service.Event, touch bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	branch, _, err := activeBranch(ctx, tx, id)
	if err != nil {
		return err
	}
	for i, ev := range events {
		ev.Seq = 0
		if ev.T == 0 {
			ev.T = time.Now().UnixMilli()
		}
		events[i], err = s.appendEventTx(ctx, tx, branch, ev, nil)
		if err != nil {
			return err
		}
		if !touch || (ev.Type != "user" && ev.Type != "complete" && ev.Type != "error") {
			continue
		}
		meta, raw, err := readMeta(ctx, tx, id)
		if err != nil {
			return err
		}
		meta.LastMessageAt = ev.T
		if err = writeMetaTx(ctx, tx, meta, raw); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// appendEventTx deliberately does not mutate chat metadata: import must retain
// the exact legacy metadata snapshot, and copied history is not new activity.
func (s eventStore) appendEventTx(ctx context.Context, tx *sql.Tx, branch string, ev service.Event, raw []byte) (service.Event, error) {
	var last, ordinal, start int64
	var turnID string
	var hasUser bool
	if err := tx.QueryRowContext(ctx, "SELECT last_seq,last_turn_ordinal,last_turn_id,last_turn_start_seq,last_turn_has_user FROM branches WHERE id=?", branch).Scan(&last, &ordinal, &turnID, &start, &hasUser); err != nil {
		return ev, err
	}
	if ev.Seq == 0 {
		ev.Seq = last + 1
	}
	if ev.Seq <= last {
		return ev, fmt.Errorf("event sequence %d does not follow %d", ev.Seq, last)
	}
	ev.NormalizeSession()
	payload, err := json.Marshal(ev)
	if err != nil {
		return ev, err
	}
	// Imported events need a separate source record only when normalization changed its bytes.
	if bytes.Equal(raw, payload) {
		raw = nil
	}
	fresh := start == 0 || service.EventStartsTranscriptTurn(turnID, hasUser, true, ev)
	if fresh {
		ordinal++
		turnID = ev.TurnID
		hasUser = ev.Type == "user"
		start = ev.Seq
	} else {
		if turnID == "" && ev.TurnID != "" {
			turnID = ev.TurnID
			// Legacy streams can reveal their turn identifier after the first
			// event. Only update the index fields; original payloads stay intact.
			if _, err = tx.ExecContext(ctx, "UPDATE events SET turn_key=? WHERE branch_id=? AND turn_ordinal=?", turnID, branch, ordinal); err != nil {
				return ev, err
			}
		}
		hasUser = hasUser || ev.Type == "user"
	}
	key, mode, visible := transcriptItemIdentity(ev, ev.Seq)
	itemStart := ev.Seq
	if visible && mode != chat.TranscriptItemSingle {
		err = tx.QueryRowContext(ctx, "SELECT item_start_seq FROM events WHERE branch_id=? AND turn_ordinal=? AND item_key=? ORDER BY seq DESC LIMIT 1", branch, ordinal, key).Scan(&itemStart)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return ev, err
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO events
	 (branch_id,seq,t,event_type,turn_id,payload_json,raw_json,turn_ordinal,turn_start_seq,turn_key,item_key,item_mode,item_start_seq,visible)
	 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, branch, ev.Seq, ev.T, ev.Type, ev.TurnID, payload, raw, ordinal, start, turnID, key, mode, itemStart, visible); err != nil {
		return ev, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE branches SET last_seq=?,last_turn_ordinal=?,last_turn_id=?,last_turn_start_seq=?,last_turn_has_user=? WHERE id=?", ev.Seq, ordinal, turnID, start, hasUser, branch)
	return ev, err
}
