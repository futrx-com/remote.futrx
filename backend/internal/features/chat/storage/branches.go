package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// branchStore is the Store's branches: forking a chat as a new branch,
// rewinding or truncating its active branch, deleting a chat, and verifying
// the branch graph.
type branchStore struct{ *Store }

// branchSegment is one branch of a chat's lineage and the last sequence the
// chat reads from it.
type branchSegment struct {
	id      string
	through int64
}

// inheritedTurnOrdinal returns the turn ordinal of the last event a fork of
// parent at cutoff inherits, or zero when it inherits none.
func inheritedTurnOrdinal(ctx context.Context, tx *sql.Tx, parent string, cutoff int64) (int64, error) {
	var ordinal int64
	err := tx.QueryRowContext(ctx, chat.LineageSQL+`SELECT e.turn_ordinal FROM lineage l JOIN events e ON e.branch_id=l.id WHERE e.seq<=l.max_seq ORDER BY e.seq DESC LIMIT 1`, parent, cutoff).Scan(&ordinal)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return ordinal, err
}

// ForkChat creates the chat target as a new branch of source's active branch
// at sequence cutoff, or at its end when cutoff is -1. The fork shares the
// parent's events instead of copying them and starts without native session
// IDs.
func (s branchStore) ForkChat(ctx context.Context, source service.ID, target service.Meta, cutoff int64) (service.Meta, error) {
	target = normalizeMeta(target)
	if !service.ValidID(target.ID) {
		return service.Meta{}, chat.ErrInvalidID
	}
	target.ClearSessionIDs()
	target.ForkPending = false
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return target, err
	}
	defer tx.Rollback()
	parent, last, err := activeBranch(ctx, tx, source)
	if err != nil {
		return target, err
	}
	if cutoff == -1 {
		cutoff = last
	}
	if cutoff < 0 || cutoff > last {
		return target, fmt.Errorf("fork sequence %d is outside history", cutoff)
	}
	branch, err := s.createChatTx(ctx, tx, target, nil)
	if err != nil {
		return target, err
	}
	ordinal, err := inheritedTurnOrdinal(ctx, tx, parent, cutoff)
	if err != nil {
		return target, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE branches SET parent_branch_id=?,fork_seq=?,last_seq=?,last_turn_ordinal=? WHERE id=?", parent, cutoff, cutoff, ordinal, branch); err != nil {
		return target, err
	}
	return target, tx.Commit()
}

// TruncateEventsBefore rewinds the chat to before the time before and returns
// the events it keeps.
func (s branchStore) TruncateEventsBefore(ctx context.Context, id service.ID, before int64) ([]service.Event, error) {
	if err := s.RewindBranch(ctx, id, before); err != nil {
		return nil, err
	}
	return s.ReadEvents(ctx, id)
}

// RewindBranch switches history atomically without materializing the retained
// prefix. HTTP callers can then request the ordinary bounded transcript page.
func (s branchStore) RewindBranch(ctx context.Context, id service.ID, before int64) error {
	if before <= 0 {
		return chat.ErrInvalidRewindTimestamp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	parent, last, err := activeBranch(ctx, tx, id)
	if err != nil {
		return err
	}
	var first sql.NullInt64
	err = tx.QueryRowContext(ctx, chat.LineageSQL+`SELECT min(e.seq) FROM lineage l JOIN events e ON e.branch_id=l.id WHERE e.seq<=l.max_seq AND e.t>=?`, parent, last, before).Scan(&first)
	if err != nil {
		return err
	}
	cutoff := last
	if first.Valid {
		cutoff = first.Int64 - 1
	}
	// Respect actual sequence gaps in legacy imports; the bookmark is a valid
	// retained event boundary rather than a number without a corresponding row.
	var retained, lastT int64
	err = tx.QueryRowContext(ctx, chat.LineageSQL+`SELECT coalesce(max(e.seq),0),coalesce(max(e.t),0) FROM lineage l JOIN events e ON e.branch_id=l.id WHERE e.seq<=l.max_seq`, parent, cutoff).Scan(&retained, &lastT)
	if err != nil {
		return err
	}
	cutoff = retained
	ordinal, err := inheritedTurnOrdinal(ctx, tx, parent, cutoff)
	if err != nil {
		return err
	}
	branch := newID()
	_, err = tx.ExecContext(ctx, "INSERT INTO branches(id,chat_id,parent_branch_id,fork_seq,last_seq,last_turn_ordinal) VALUES(?,?,?,?,?,?)", branch, id, parent, cutoff, cutoff, ordinal)
	if err != nil {
		return err
	}
	meta, raw, err := readMeta(ctx, tx, id)
	if err != nil {
		return err
	}
	meta.ClearSessionIDs()
	meta.ForkPending = false
	if lastT == 0 {
		lastT = meta.CreatedAt
	}
	meta.LastMessageAt = lastT
	if err = writeMetaTx(ctx, tx, meta, raw); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE chats SET active_branch_id=?,sessions_json='{}' WHERE id=?", branch, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete removes the chat, its import checkpoint, and each of its branches
// that no other chat still forks from.
func (s branchStore) Delete(ctx context.Context, id service.ID) error {
	if !service.ValidID(id) {
		return chat.ErrInvalidID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Import checkpoints are bookkeeping, not a reason to retain a deleted chat.
	if _, err = tx.ExecContext(ctx, "DELETE FROM conversation_imports WHERE chat_id=?", id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM chats WHERE id=?", id); err != nil {
		return err
	}
	if err = pruneChatBranches(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// pruneChatBranches deletes the deleted chat's branches that no branch forks
// from, then each parent that frees whose chat is also gone.
func pruneChatBranches(ctx context.Context, tx *sql.Tx, id service.ID) error {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM branches WHERE chat_id=?", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var candidates []string
	for rows.Next() {
		var branch string
		if err := rows.Scan(&branch); err != nil {
			return err
		}
		candidates = append(candidates, branch)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	// Removing a leaf can free its parent, even if the parent's chat was deleted earlier.
	for len(candidates) > 0 {
		branch := candidates[len(candidates)-1]
		candidates = candidates[:len(candidates)-1]
		var parent sql.NullString
		err := tx.QueryRowContext(ctx, `DELETE FROM branches WHERE id=?
 AND NOT EXISTS (SELECT 1 FROM chats WHERE id=branches.chat_id)
 AND NOT EXISTS (SELECT 1 FROM branches child WHERE child.parent_branch_id=branches.id)
 RETURNING parent_branch_id`, branch).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if parent.Valid {
			candidates = append(candidates, parent.String)
		}
	}
	return nil
}

// Verify performs an explicit, potentially expensive maintenance integrity
// check. Ordinary startup checks schema identity without scanning all events.
func (s branchStore) Verify(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var result string
		if err = rows.Scan(&result); err != nil {
			return err
		}
		if result != "ok" {
			return errors.New(result)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows.Close()
	fk, err := s.db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer fk.Close()
	if fk.Next() {
		return errors.New("conversation foreign key check failed")
	}
	return fk.Err()
}

// branchSegments returns branch's lineage through sequence through: the
// branch itself first, then each ancestor up to the fork point its child
// inherits.
func branchSegments(ctx context.Context, q sqlQuerier, branch string, through int64) ([]branchSegment, error) {
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE lineage(id,max_seq,depth) AS (
 SELECT ?,?,0 UNION ALL SELECT b.parent_branch_id,min(l.max_seq,b.fork_seq),depth+1
 FROM lineage l JOIN branches b ON b.id=l.id WHERE b.parent_branch_id IS NOT NULL
 ) SELECT id,max_seq FROM lineage ORDER BY depth`, branch, through)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []branchSegment
	for rows.Next() {
		var seg branchSegment
		if err = rows.Scan(&seg.id, &seg.through); err != nil {
			return nil, err
		}
		out = append(out, seg)
	}
	return out, rows.Err()
}
