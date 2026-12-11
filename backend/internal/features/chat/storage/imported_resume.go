package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// An import bookmark may refer to the implicit default account. On a rewind the
// bookmark is gone, but the import boundary and retained completion are immutable.
func importedResume(ctx context.Context, tx *sql.Tx, in service.RunPreparation, branch string, tail int64, sessions map[string]sessionState) (sessionState, string, *service.ImportedTurn, error) {
	var empty sessionState
	seed := sessions[sessionKey(in.Provider, "")]
	hasSeed := seed.State == "legacy_assumed" && seed.NativeSessionID != ""
	var source string
	var end, retained int64
	err := tx.QueryRowContext(ctx, chat.LineageSQL+`SELECT i.branch_id,i.last_seq,min(i.last_seq,l.max_seq)
		FROM conversation_imports i JOIN lineage l ON i.branch_id=l.id
		WHERE i.chat_id=? AND i.status='complete'`, branch, tail, in.ChatID).Scan(&source, &end, &retained)
	if errors.Is(err, sql.ErrNoRows) {
		return empty, "", nil, nil
	}
	if err != nil {
		return empty, "", nil, err
	}
	if retained == 0 || (!hasSeed && branch == source) {
		return empty, "", nil, nil
	}
	fork := branch != source
	for key, s := range sessions {
		var owner [2]string
		if err := json.Unmarshal([]byte(key), &owner); err != nil {
			return empty, "", nil, err
		}
		if owner[0] != string(in.Provider) || owner[1] == "" {
			continue
		}
		if !s.Recovering && (s.State == "ready" || s.State == "legacy_assumed") {
			return empty, "", nil, nil
		}
		if s.State != "unverified" {
			fork = true
		}
	}

	// Read the last retained completion, not a session or turn created by a
	// failed replay. The same branch may contain post-import attempts.
	var seq int64
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT seq,payload_json FROM events WHERE branch_id=? AND seq<=?
		AND event_type='complete' ORDER BY seq DESC LIMIT 1`, source, retained).Scan(&seq, &raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return empty, "", nil, err
	}
	var completion service.Event
	if raw != nil {
		if err := json.Unmarshal(raw, &completion); err != nil {
			return empty, "", nil, err
		}
	}
	if !hasSeed && completion.Provider != in.Provider {
		return empty, "", nil, nil
	}
	nativeID := ""
	cursor := ""
	if n := completion.Native; n != nil && completion.Provider == in.Provider {
		nativeID = n.ThreadID
		if n.Method == "turn/completed" && completion.Status == "completed" {
			cursor = n.TurnID
		}
	}
	if nativeID == "" && completion.Provider == in.Provider {
		// Some older completions omitted the native envelope. Session changes
		// were still recorded separately, before the associated completion.
		err = tx.QueryRowContext(ctx, `SELECT coalesce(json_extract(payload_json,'$.sessionId'),'')
			FROM events WHERE branch_id=? AND seq<=? AND event_type='session'
			AND json_extract(payload_json,'$.provider')=? ORDER BY seq DESC LIMIT 1`, source, seq, in.Provider).Scan(&nativeID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return empty, "", nil, err
		}
	}
	turn := &service.ImportedTurn{}
	if nativeID != "" && (!hasSeed || nativeID == seed.NativeSessionID) {
		turn = &service.ImportedTurn{AccountID: completion.AccountID, TurnID: completion.TurnID, CompletedAt: completion.T}
	} else if hasSeed && !fork {
		nativeID, cursor = seed.NativeSessionID, ""
	} else {
		return empty, "", nil, service.UnverifiedSessionError()
	}
	if fork && in.Provider == chat.ProviderClaude && nativeID != "" {
		cursor, err = importedClaudeCursor(ctx, tx, source, seq, nativeID)
		if err != nil {
			return empty, "", nil, err
		}
	}
	// The caller resolves ownership before deciding whether this imported turn
	// is a receiver bookmark or whether a newer giver should supply the history.
	turn.CannotFork = fork && (!in.AllowNativeFork || cursor == "")

	s := sessionState{Recovering: true, State: "ready", NativeSessionID: nativeID, NativeConversationID: string(in.ChatID), HistoryThroughSeq: end}
	if fork {
		s.HistoryThroughSeq, s.ForkFromSessionID = seq, nativeID
	} else {
		cursor = ""
	}
	return s, cursor, turn, nil
}

// Claude forks at a top-level assistant message UUID. A stream delta, tool
// message, or result UUID cannot identify this boundary.
func importedClaudeCursor(ctx context.Context, tx *sql.Tx, branch string, seq int64, session string) (string, error) {
	var cursor string
	err := tx.QueryRowContext(ctx, `WITH messages AS (
		SELECT seq,coalesce(payload_json -> '$.native.payload',payload_json -> '$.raw') AS msg FROM events
		WHERE branch_id=?1 AND turn_ordinal=(SELECT turn_ordinal FROM events WHERE branch_id=?1 AND seq=?2) AND seq<=?2
	), last AS (
		SELECT msg FROM messages WHERE json_extract(msg,'$.session_id')=?3 AND json_extract(msg,'$.type') IN ('user','assistant')
		AND coalesce(json_extract(msg,'$.parent_tool_use_id'),'')='' ORDER BY seq DESC LIMIT 1
	)
	SELECT coalesce(json_extract(msg,'$.uuid'),'') FROM last WHERE json_extract(msg,'$.type')='assistant'
	AND coalesce(json_extract(msg,'$.error'),'')='' AND coalesce(json_extract(msg,'$.message.stop_reason'),'')!='tool_use'
	AND EXISTS(SELECT 1 FROM json_each(msg,'$.message.content') WHERE CASE WHEN type='object' THEN value ->> '$.type' END='text')
	AND NOT EXISTS(SELECT 1 FROM json_each(msg,'$.message.content') WHERE CASE WHEN type='object' THEN value ->> '$.type' END='tool_use')`, branch, seq, session).Scan(&cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return cursor, err
}
