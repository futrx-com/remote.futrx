package codexharness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/google/uuid"
)

// rolloutRow is one line of a Codex rollout JSONL file: its type and raw
// payload.
type rolloutRow struct {
	Type    string
	Payload json.RawMessage
}

// rolloutFiles reads a Codex home's rollout files: on a Target for the
// hand-written run loop, or through a Machine for an adapter's export.
type rolloutFiles interface {
	// Lines visits the lines of the file at path, up to byte end when it is
	// not negative, until visit says it is done.
	Lines(ctx context.Context, path string, end int64, visit func([]byte) (bool, error)) error
	// Matches returns the files under root matching pattern.
	Matches(ctx context.Context, root, pattern string) ([]string, error)
	// SessionFile returns path, resolved, when it lies strictly inside root.
	SessionFile(ctx context.Context, root, path string) (string, error)
}

// rolloutHistory rebuilds a thread's model-visible history from its rollout
// file and, for forks, its ancestors' rollouts. It records whether the history
// is readable (not rolled back) and complete (the cursor turn finished).
type rolloutHistory struct {
	target             rolloutFiles
	root, cursor       string
	seen               map[string]bool
	items              []json.RawMessage
	instructions       json.RawMessage
	readable, complete bool
}

// validThread reports whether id is a canonical lowercase UUID, which keeps a
// thread ID safe to use in file names and glob patterns.
func validThread(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u.String() == id
}

// replacement decodes the replacement history of a compacted rollout row.
func replacement(payload json.RawMessage) ([]json.RawMessage, error) {
	var data struct {
		History []json.RawMessage `json:"replacement_history"`
	}
	err := json.Unmarshal(payload, &data)
	return data.History, err
}

// load reads the rollout at path for thread id, up to limit bytes (-1 for the
// whole file): it validates the header, loading any parent first, applies each
// later row, and stops once the history is complete. fork marks the requested
// thread itself rather than an ancestor. It fails on an empty rollout or a
// cycle in the fork ancestry.
func (h *rolloutHistory) load(ctx context.Context, path, id string, limit int64, fork bool) error {
	if h.seen[id] {
		return errors.New("cycle in native rollout ancestry")
	}
	h.seen[id] = true
	first := true
	err := h.target.Lines(ctx, path, limit, func(line []byte) (bool, error) {
		if first {
			first = false
			err := h.header(ctx, line, id, fork)
			return h.complete, err
		}
		err := h.add(line)
		return h.complete, err
	})
	if err == nil && first {
		return errors.New("empty native rollout")
	}
	return err
}

// header validates a rollout's session_meta line for thread id, keeps the base
// instructions when fork is set, and, if the thread was forked from a parent,
// loads the parent's rollout up to the recorded byte offset first.
func (h *rolloutHistory) header(ctx context.Context, line []byte, id string, fork bool) error {
	var header struct {
		Type    string
		Payload struct {
			ID           string
			Instructions json.RawMessage `json:"base_instructions"`
			Base         *struct {
				Thread string `json:"thread_id"`
				End    *int64 `json:"end_byte_offset"`
			} `json:"history_base"`
		}
	}
	if err := json.Unmarshal(line, &header); err != nil {
		return err
	}
	if header.Type != "session_meta" || header.Payload.ID != id {
		return errors.New("invalid native rollout header")
	}
	if fork {
		h.instructions = header.Payload.Instructions
	}
	if base := header.Payload.Base; base != nil {
		if !validThread(base.Thread) || base.End == nil || *base.End < 0 {
			return errors.New("invalid parent rollout reference")
		}
		parent, err := h.parent(ctx, base.Thread)
		if err != nil {
			return err
		}
		if err = h.load(ctx, parent, base.Thread, *base.End, false); err != nil {
			return err
		}
	}
	return nil
}

// add applies one rollout row: a compaction replaces the history (which stays
// readable only if the compaction carries one), a response item is appended,
// a rollback makes the history unreadable, and the cursor turn's
// task_complete marks it complete.
func (h *rolloutHistory) add(line []byte) error {
	var row rolloutRow
	if err := json.Unmarshal(line, &row); err != nil {
		return err
	}
	switch row.Type {
	case "compacted":
		items, err := replacement(row.Payload)
		h.items = items
		if err != nil {
			return err
		}
		h.readable = h.items != nil
	case "response_item":
		h.items = append(h.items, row.Payload)
	case "event_msg":
		var e struct {
			Type string
			Turn string `json:"turn_id"`
		}
		if err := json.Unmarshal(row.Payload, &e); err != nil {
			return err
		}
		if e.Type == "thread_rolled_back" {
			h.readable = false
		}
		h.complete = e.Type == "task_complete" && h.cursor != "" && e.Turn == h.cursor
	}
	return nil
}

// parent finds the single rollout file of parent thread id in the Codex
// home's sessions or archived_sessions directory, failing with
// ErrCompactionUnavailable when there is none.
func (h *rolloutHistory) parent(ctx context.Context, id string) (string, error) {
	var found []string
	for _, location := range []struct{ dir, pattern string }{{"sessions", "*/*/*/"}, {"archived_sessions", ""}} {
		root := filepath.Join(h.root, location.dir)
		paths, err := h.target.Matches(ctx, root, location.pattern+"rollout-*-"+id+".jsonl")
		if err != nil {
			return "", err
		}
		for _, p := range paths {
			resolved, err := h.target.SessionFile(ctx, root, p)
			if err != nil {
				return "", err
			}
			found = append(found, resolved)
		}
	}
	if len(found) == 0 {
		return "", fmt.Errorf("%w: missing Codex parent rollout", service.ErrCompactionUnavailable)
	}
	if len(found) != 1 {
		return "", errors.New("cannot locate unique parent rollout")
	}
	return found[0], nil
}

// snapshotItems returns the history of thread, whose rollout is at path in
// the Codex home, with its ancestors' and its base instructions first, as a
// JSON array of rollout items. It fails unless the history is readable and
// reaches the completed cursor turn, when one is given.
func snapshotItems(ctx context.Context, files rolloutFiles, home, path, thread, cursor string) (json.RawMessage, error) {
	h := rolloutHistory{target: files, root: home, cursor: cursor, seen: map[string]bool{}, readable: true}
	if err := h.load(ctx, path, thread, -1, true); err != nil {
		return nil, err
	}
	if !h.readable || len(h.items) == 0 || (cursor != "" && !h.complete) {
		return nil, errors.New("cannot verify the completed Codex turn in the fork rollout")
	}
	if len(h.instructions) > 0 && string(h.instructions) != "null" {
		item, err := json.Marshal(map[string]any{"type": "base_instructions", "instructions": h.instructions})
		if err != nil {
			return nil, err
		}
		h.items = append([]json.RawMessage{item}, h.items...)
	}
	return json.Marshal(h.items)
}

// checkRolloutName reports an error unless thread is a canonical UUID and
// path names its rollout file.
func checkRolloutName(path, thread string) error {
	name := filepath.Base(path)
	if !validThread(thread) || !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, "-"+thread+".jsonl") {
		return errors.New("invalid native fork rollout")
	}
	return nil
}
