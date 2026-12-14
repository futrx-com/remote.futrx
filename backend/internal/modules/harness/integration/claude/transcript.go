package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// retainedSegment is compact metadata naming the messages a compaction kept
// verbatim: their anchor, head and tail UUIDs, or all their UUIDs in order.
type retainedSegment struct {
	AnchorUUID, HeadUUID, TailUUID string
	UUIDs                          []string
}

// claudeRecord is the part of a Claude transcript record used to rebuild the
// main conversation chain and find compact boundaries.
type claudeRecord struct {
	Type, Subtype, UUID, TeamName string
	Parent                        json.RawMessage `json:"parentUuid"`
	IsSidechain                   bool
	CompactMetadata               struct {
		Trigger                             string
		PreservedMessages, PreservedSegment *retainedSegment
	}
}

// claudeChain indexes one transcript's main-thread records by UUID: each
// record's parent, its raw line, and the compact boundaries.
type claudeChain struct {
	parents    map[string]string
	rows       map[string]json.RawMessage
	boundaries map[string]claudeRecord
}

// sessionAttachment reports whether kind is an attachment Claude Code
// records about its own session rather than the conversation: the working
// directory and git status, the model, the date, the tools, subagents,
// skills, and MCP instructions it offers, and its remote session. The
// harness that takes over has its own, so the context a handoff exports
// leaves them out; a skill listing alone is about 15 KB. Attachments of the
// conversation, such as a file the user mentioned or a skill a turn
// invoked, stay.
func sessionAttachment(kind string) bool {
	switch kind {
	case "environment", "session_context", "model", "date", "date_change",
		"deferred_tools_delta", "agent_listing_delta", "skill_listing",
		"mcp_instructions_delta", "remote_session_change":
		return true
	}
	return false
}

// extraSummaryNewlines matches the blank lines Claude Code collapses when it
// saves a compact summary.
var extraSummaryNewlines = regexp.MustCompile(`\n{3,}`)

// savedCompactSummary returns receipt, the model's summary the PostCompact
// hook reports, formatted as Claude Code saves it in the transcript.
func savedCompactSummary(receipt string) string {
	text := receipt
	before, rest, ok := strings.Cut(text, "<analysis>")
	if ok && !strings.Contains(before, "<summary>") {
		if _, after, closed := strings.Cut(rest, "</analysis>"); closed {
			text = before + after
		}
	}
	before, rest, ok = strings.Cut(text, "<summary>")
	if ok {
		if body, after, closed := strings.Cut(rest, "</summary>"); closed {
			body = strings.TrimSpace(body)
			if body == "" {
				return ""
			}
			text = before + "Summary:\n" + body + after
		}
	}
	return strings.TrimSpace(extraSummaryNewlines.ReplaceAllString(text, "\n\n"))
}

// readChain indexes the main-thread records of transcript, up to the record
// through when set, and returns them with their UUIDs in order.
func readChain(transcript []byte, through string) (claudeChain, []string, error) {
	c := claudeChain{map[string]string{}, map[string]json.RawMessage{}, map[string]claudeRecord{}}
	var order []string
	for _, line := range bytes.Split(transcript, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var r claudeRecord
		if err := json.Unmarshal(line, &r); err != nil {
			return claudeChain{}, nil, err
		}
		if r.UUID == "" || r.Parent == nil || r.IsSidechain || r.TeamName != "" {
			continue
		}
		var parent string
		if err := json.Unmarshal(r.Parent, &parent); err != nil {
			return claudeChain{}, nil, err
		}
		order = append(order, r.UUID)
		c.parents[r.UUID] = parent
		c.rows[r.UUID] = line
		if r.Subtype == "compact_boundary" {
			c.boundaries[r.UUID] = r
		}
		if through != "" && through == r.UUID {
			break
		}
	}
	return c, order, nil
}

// walk follows parent links from start up to, but not including, stop and
// returns the UUIDs visited, newest first. It errors on a missing link or a
// cycle.
func (c claudeChain) walk(start, stop string) ([]string, error) {
	var keys []string
	seen := map[string]bool{}
	for key := start; key != stop; {
		parent, ok := c.parents[key]
		if !ok || seen[key] {
			return nil, errors.New("broken Claude transcript ancestry")
		}
		keys = append(keys, key)
		seen[key] = true
		key = parent
	}
	return keys, nil
}

// restorePreserved splices the messages a compact boundary preserved back
// into the chain after their anchor, moving the anchor's other children onto
// the last preserved message. It does nothing when none were preserved and
// errors when the segment refers to missing records.
func (c claudeChain) restorePreserved(boundary claudeRecord) error {
	segment := boundary.CompactMetadata.PreservedMessages
	if segment == nil {
		segment = boundary.CompactMetadata.PreservedSegment
	}
	if segment == nil {
		return nil
	}
	kept := segment.UUIDs
	if kept == nil {
		keys, err := c.walk(segment.TailUUID, segment.HeadUUID)
		if err != nil {
			return err
		}
		kept = append(keys, segment.HeadUUID)
		slices.Reverse(kept)
	}
	if len(kept) == 0 || c.rows[segment.AnchorUUID] == nil {
		return errors.New("incomplete Claude preserved segment")
	}
	seen := map[string]bool{segment.AnchorUUID: true}
	for _, k := range kept {
		if seen[k] || c.rows[k] == nil {
			return errors.New("invalid preserved Claude message")
		}
		seen[k] = true
	}
	for k, parent := range c.parents {
		if parent == segment.AnchorUUID && !seen[k] {
			c.parents[k] = kept[len(kept)-1]
		}
	}
	prev := segment.AnchorUUID
	for _, k := range kept {
		c.parents[k] = prev
		prev = k
	}
	return nil
}

// activeContext returns, as a JSON array of raw transcript records, the
// active conversation of transcript, a session's JSON lines, after the
// latest compact boundary up to the leaf: through when set, otherwise the
// newest record without children. A set boundary must be that manual
// compact boundary, and a set summary must appear in a compact summary
// record. Progress records and synthetic API errors are left out.
func activeContext(transcript []byte, through, boundary, summary string) ([]byte, error) {
	c, order, err := readChain(transcript, through)
	if err != nil {
		return nil, err
	}
	if boundary != "" {
		// The last attachment can still point into the pre-compact history.
		// Restore the reported boundary's links before selecting and verifying the leaf.
		if err := c.restorePreserved(c.boundaries[boundary]); err != nil {
			return nil, err
		}
	}
	leaf := through
	if leaf == "" {
		usedAsParent := make(map[string]bool, len(c.parents))
		for _, parent := range c.parents {
			usedAsParent[parent] = true
		}
		for i := len(order) - 1; i >= 0; i-- {
			if !usedAsParent[order[i]] {
				leaf = order[i]
				break
			}
		}
	}
	if leaf == "" || c.rows[leaf] == nil {
		return nil, errors.New("missing retained Claude turn")
	}
	key := leaf
	seen := map[string]bool{}
	for key != "" && c.boundaries[key].UUID == "" {
		parent, ok := c.parents[key]
		if !ok || seen[key] {
			return nil, errors.New("broken Claude transcript ancestry")
		}
		seen[key] = true
		key = parent
	}
	if boundary != "" && (key != boundary || c.boundaries[key].CompactMetadata.Trigger != "manual") {
		return nil, errors.New("active Claude turn does not reach the manual compact boundary")
	}
	if boundary == "" {
		if err := c.restorePreserved(c.boundaries[key]); err != nil {
			return nil, err
		}
	}
	keys, err := c.walk(leaf, key)
	if err != nil {
		return nil, err
	}
	slices.Reverse(keys)
	var rows []json.RawMessage
	matched := summary == ""
	formatted := savedCompactSummary(summary)
	matches := func(text string) bool {
		return strings.Contains(text, summary) || (formatted != "" && strings.Contains(text, formatted))
	}
	for _, k := range keys {
		var r struct {
			Type              string
			IsCompactSummary  bool
			IsAPIErrorMessage bool `json:"isApiErrorMessage"`
			Message           struct{ Content json.RawMessage }
			Attachment        struct{ Type string }
		}
		if err := json.Unmarshal(c.rows[k], &r); err != nil {
			return nil, err
		}
		// Claude records synthetic API failures in the transcript even though
		// they aren't model replies. Their UUIDs still bound the retained input,
		// as those of the session's attachments do.
		if r.Type == "progress" || (r.Type == "assistant" && r.IsAPIErrorMessage) ||
			(r.Type == "attachment" && sessionAttachment(r.Attachment.Type)) {
			continue
		}
		rows = append(rows, c.rows[k])
		if r.IsCompactSummary && !matched {
			var text string
			if json.Unmarshal(r.Message.Content, &text) == nil {
				matched = matches(text)
			} else {
				var blocks []struct{ Text string }
				if json.Unmarshal(r.Message.Content, &blocks) == nil {
					for _, b := range blocks {
						if matches(b.Text) {
							matched = true
							break
						}
					}
				}
			}
		}
	}
	if !matched || len(rows) == 0 {
		return nil, errors.New("Claude retained history is missing its context or fresh summary")
	}
	return json.Marshal(rows)
}
