package service

import (
	"encoding/json"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// compactedExports keeps each chat's latest giver compaction, for the exact
// giver state it compacted, so a send retried after its receiver failed
// (out of quota, signed out) reuses the summary instead of compacting, and
// spending the giver's quota, again. It keeps run.CompactedExportsKept
// chats, dropping the oldest.
type compactedExports struct {
	mu      sync.Mutex
	entries []compactedExport
}

// compactedExport is one giver compaction: the chat, the giver state it
// compacted, and the compacted context.
type compactedExport struct {
	chat   chat.ID
	source chat.NativeSource
	data   json.RawMessage
}

// get returns the compaction of source kept for the chat id, or nil.
func (e *compactedExports) get(id chat.ID, source chat.NativeSource) json.RawMessage {
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, entry := range e.entries {
		if entry.chat == id && entry.source == source {
			return entry.data
		}
	}
	return nil
}

// put keeps data as the chat id's compaction of source, replacing the
// chat's earlier one.
func (e *compactedExports) put(id chat.ID, source chat.NativeSource, data json.RawMessage) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	kept := e.entries[:0]
	for _, entry := range e.entries {
		if entry.chat != id {
			kept = append(kept, entry)
		}
	}
	e.entries = append(kept, compactedExport{chat: id, source: source, data: data})
	if over := len(e.entries) - run.CompactedExportsKept; over > 0 {
		e.entries = e.entries[over:]
	}
}
