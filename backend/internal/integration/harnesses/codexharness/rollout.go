package codexharness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/google/uuid"
)

type rolloutRow struct {
	Type    string
	Payload json.RawMessage
}
type rolloutHistory struct {
	target             harnessruntime.Target
	root, cursor       string
	seen               map[string]bool
	items              []json.RawMessage
	instructions       json.RawMessage
	readable, complete bool
}

func validThread(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u.String() == id
}

func (r *exportRollout) file(ctx context.Context, thread string) (harnessruntime.Target, string, error) {
	target := harnessruntime.Target{}
	if r.container != "" {
		target.Container = &harnessruntime.ContainerCommandSpec{ContainerName: r.container}
	}
	path, err := target.SessionFile(ctx, filepath.Join(r.home, "sessions"), r.path)
	name := filepath.Base(path)
	if err != nil {
		return target, "", err
	}
	if !validThread(thread) || !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, "-"+thread+".jsonl") {
		return target, "", errors.New("invalid native fork rollout")
	}
	return target, path, nil
}

func (r *exportRollout) read(ctx context.Context, thread, operation string) (string, error) {
	target, path, err := r.file(ctx, thread)
	if err != nil {
		return "", err
	}
	if operation == "snapshot" {
		h := rolloutHistory{target: target, root: r.home, cursor: r.cursor, seen: map[string]bool{}, readable: true}
		if err = h.load(ctx, path, thread, -1, true); err != nil {
			return "", err
		}
		if !h.readable || len(h.items) == 0 || (r.cursor != "" && !h.complete) {
			return "", errors.New("cannot verify the completed Codex turn in the fork rollout")
		}
		if len(h.instructions) > 0 && string(h.instructions) != "null" {
			item, err := json.Marshal(map[string]any{"type": "base_instructions", "instructions": h.instructions})
			if err != nil {
				return "", err
			}
			h.items = append([]json.RawMessage{item}, h.items...)
		}
		items, err := json.Marshal(h.items)
		return string(items), err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var items []json.RawMessage
	err = target.Follow(ctx, path, r.offset, func(line []byte) (bool, error) {
		var row rolloutRow
		if err := json.Unmarshal(line, &row); err != nil {
			return false, err
		}
		if row.Type != "compacted" {
			return false, nil
		}
		items, err = replacement(row.Payload)
		if err == nil && len(items) == 0 {
			err = errors.New("native compaction checkpoint has no replacement history")
		}
		return true, err
	})
	if err != nil {
		return "", fmt.Errorf("read fresh native checkpoint: %w", err)
	}
	out, err := json.Marshal(items)
	return string(out), err
}

func replacement(payload json.RawMessage) ([]json.RawMessage, error) {
	var data struct {
		History []json.RawMessage `json:"replacement_history"`
	}
	err := json.Unmarshal(payload, &data)
	return data.History, err
}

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
		return "", fmt.Errorf("%w: missing Codex parent rollout", harness.ErrCompactionUnavailable)
	}
	if len(found) != 1 {
		return "", errors.New("cannot locate unique parent rollout")
	}
	return found[0], nil
}
