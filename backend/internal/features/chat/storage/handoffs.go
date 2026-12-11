package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// runStore is the Store's conversation runtime: preparing a run's native
// session and history, and recording its input, acceptance, and outcome.
type runStore struct{ *Store }

// One entry per provider/account describes only the current branch's resumable
// native session. Attempts and delivered prompts are not separate stored history.
type sessionState struct {
	BoundInstructionsKey string `json:"boundInstructionsKey,omitempty"`
	Recovering           bool   `json:"recovering,omitempty"`
	ContextTokens        int64  `json:"contextTokens,omitempty"`
	NativeSessionID      string `json:"nativeSessionId,omitempty"`
	NativeConversationID string `json:"nativeConversationId,omitempty"`
	ForkFromSessionID    string `json:"forkFromSessionId,omitempty"`
	HistoryThroughSeq    int64  `json:"historyThroughSeq"`
	State                string `json:"state"`
	BeforeHandoff        string `json:"beforeHandoff,omitempty"`
	RunID                string `json:"runId,omitempty"`
	DeliveryMethod       string `json:"deliveryMethod,omitempty"`
}

// sessionKey returns the key of a provider and account's entry in a chat's
// session map.
func sessionKey(provider service.Provider, account string) string {
	key, _ := json.Marshal([2]string{string(provider), account})
	return string(key)
}

var _ service.ConversationRuntime = (*Store)(nil)

// SeedLegacySessionsTx makes only the migration assumption selected by the
// operator: the last assigned harness owns the imported prefix.
func SeedLegacySessionsTx(ctx context.Context, tx *sql.Tx, meta service.Meta, lastSeq int64) error {
	nativeID := meta.SessionID(meta.Provider)
	if nativeID == "" {
		return nil
	}
	return writeSessionsTx(ctx, tx, meta.ID, map[string]sessionState{
		sessionKey(meta.Provider, meta.AccountID): {
			NativeSessionID: nativeID, HistoryThroughSeq: lastSeq, State: "legacy_assumed",
		},
	})
}

// readSessions returns the chat's active branch, its last sequence, and the
// native session state of each provider and account.
func readSessions(ctx context.Context, q sqlQuerier, id service.ID) (string, int64, map[string]sessionState, error) {
	var branch string
	var tail int64
	var raw []byte
	err := q.QueryRowContext(ctx, `SELECT c.active_branch_id,b.last_seq,c.sessions_json
        FROM chats c JOIN branches b ON b.id=c.active_branch_id WHERE c.id=?`, id).Scan(&branch, &tail, &raw)
	if err != nil {
		return "", 0, nil, err
	}
	sessions := map[string]sessionState{}
	if err = json.Unmarshal(raw, &sessions); err != nil {
		return "", 0, nil, fmt.Errorf("decode conversation sessions: %w", err)
	}
	if sessions == nil {
		sessions = map[string]sessionState{}
	}
	return branch, tail, sessions, nil
}

// writeSessionsTx stores the chat's session map in tx.
func writeSessionsTx(ctx context.Context, tx *sql.Tx, id service.ID, sessions map[string]sessionState) error {
	raw, err := json.Marshal(sessions)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE chats SET sessions_json=? WHERE id=?", raw, id)
	return err
}

// PrepareRun reserves the run on the chat's session for its provider and
// account and returns what it starts from: the native session or checkpoint
// to resume, the history the agent has not seen, and the giver of a handoff.
// If reading that history fails, the run is finished as failed.
func (s runStore) PrepareRun(ctx context.Context, input service.RunPreparation) (service.PreparedRun, error) {
	// Reserve the run before loading its immutable history range, keeping the
	// writer lock out of potentially large history reads.
	s.mu.Lock()
	prepared, err := s.prepareRunLocked(ctx, input)
	s.mu.Unlock()
	if err != nil {
		return service.PreparedRun{}, err
	}
	if src := prepared.Source; src != nil {
		h, through := prepared.History, src.EvidenceSeq
		// Read the captured branch only when a native export leaves a gap.
		prepared.ReadRetained = func(ctx context.Context, after int64) ([]conversation.Record, error) {
			after = max(after, h.AfterSeq)
			if after >= through {
				return nil, nil
			}
			events, err := readPortableHistory(ctx, s.db, h.BranchID, after, through, true)
			return service.ConversationRecords(events), err
		}
		return prepared, nil
	}
	events, err := readPortableHistory(ctx, s.db, prepared.History.BranchID, prepared.History.AfterSeq, prepared.History.ThroughSeq, false)
	prepared.History.Records = service.ConversationRecords(events)
	if err != nil {
		finishErr := s.FinishRun(context.WithoutCancel(ctx), prepared.RunReference, service.RunOutcome{Status: "failed"})
		return service.PreparedRun{}, errors.Join(err, finishErr)
	}
	return prepared, nil
}

// prepareRunLocked chooses the run's starting session and history boundary
// and marks the session pending. The caller holds the writer lock.
func (s runStore) prepareRunLocked(ctx context.Context, input service.RunPreparation) (service.PreparedRun, error) {
	if input.RunID == "" {
		return service.PreparedRun{}, errors.New("run ID is required")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return service.PreparedRun{}, err
	}
	defer tx.Rollback()
	branch, tail, sessions, err := readSessions(ctx, tx, input.ChatID)
	if err != nil {
		return service.PreparedRun{}, err
	}
	if input.ThroughSeq != nil {
		if *input.ThroughSeq < 0 || *input.ThroughSeq > tail {
			return service.PreparedRun{}, errors.New("history boundary is outside the active branch")
		}
		tail = *input.ThroughSeq
	}
	key := sessionKey(input.Provider, input.AccountID)
	session, exists := sessions[key]
	if input.RestoreCheckpoint {
		session, exists = sessionState{}, false
	}
	// A native session with a fixed system prompt can only resume the
	// instructions it was created with. Legacy sessions have an empty key.
	if session.BoundInstructionsKey != input.BoundInstructionsKey {
		input.ForceFresh = true
	}
	var checkpoint string
	var imported *service.ImportedTurn
	if (!exists || session.State == "uncertain") && input.AllowNativeFork && !input.ForceFresh {
		// Fork at a completed turn so input accepted after it is replayed only as history.
		saved, err := retainedNativeCheckpoint(ctx, tx, branch, tail, input.Provider, input.AccountID)
		if err != nil {
			return service.PreparedRun{}, err
		}
		if saved.Cursor != "" {
			checkpoint = saved.Cursor
			session = sessionState{NativeSessionID: saved.SessionID, NativeConversationID: saved.ConversationID,
				ContextTokens: saved.ContextTokens, HistoryThroughSeq: saved.ThroughSeq, State: "ready", ForkFromSessionID: saved.SessionID}
		}
	}
	if !input.ForceFresh && checkpoint == "" && input.AccountID != "" &&
		(!exists || session.Recovering || (session.State == "uncertain" && session.HistoryThroughSeq == 0)) {
		recovered, cursor, turn, err := importedResume(ctx, tx, input, branch, tail, sessions)
		if err != nil {
			return service.PreparedRun{}, err
		}
		if turn != nil {
			session, checkpoint, imported = recovered, cursor, turn
		}
	}
	// Pending or accepted input may have reached the harness. Only resume known-good state.
	if input.ForceFresh || session.RunID != "" ||
		(session.State != "ready" && session.State != "legacy_assumed") || session.NativeSessionID == "" {
		session = sessionState{}
	}
	if session.NativeConversationID == "" {
		session.NativeConversationID = string(input.ChatID)
	}
	if session.HistoryThroughSeq > tail {
		return service.PreparedRun{}, fmt.Errorf("session bookmark %d is after history boundary %d", session.HistoryThroughSeq, tail)
	}
	prepared := service.PreparedRun{
		RunReference:         service.RunReference{ChatID: input.ChatID, BranchID: branch, RunID: input.RunID, Provider: input.Provider, AccountID: input.AccountID},
		ImportedTurn:         imported,
		ResumeID:             session.NativeSessionID,
		ContextTokens:        session.ContextTokens,
		NativeCheckpoint:     checkpoint,
		NativeConversationID: session.NativeConversationID,
		History:              conversation.History{BranchID: branch, AfterSeq: session.HistoryThroughSeq, ThroughSeq: tail},
	}
	prepared.Source, err = handoffSource(ctx, tx, prepared, sessions)
	if err != nil {
		return service.PreparedRun{}, err
	}
	if prepared.Source != nil && prepared.History.AfterSeq > 0 {
		// Verify the first user input after the receiver's bookmark before eliding
		// a history envelope embedded in the giver's native session.
		var first service.Event
		var raw []byte
		err = tx.QueryRowContext(ctx, chat.LineageSQL+`SELECT r.payload_json FROM lineage l JOIN events r ON r.branch_id=l.id
            WHERE r.seq<=l.max_seq AND r.seq>? AND r.event_type='user' AND `+chat.TurnHasEvidenceSQL+` ORDER BY r.seq LIMIT 1`, branch, tail, prepared.History.AfterSeq).Scan(&raw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return service.PreparedRun{}, err
		}
		if err == nil {
			if err = json.Unmarshal(raw, &first); err != nil {
				return service.PreparedRun{}, err
			}
			if first.Provider == prepared.Source.Provider && first.AccountID == prepared.Source.AccountID {
				prepared.FirstUnseenPrompt = first.Text
			}
		}
	}
	if prepared.Source != nil {
		session.BeforeHandoff = session.State
	}
	session.BoundInstructionsKey = input.BoundInstructionsKey
	session.State, session.RunID, session.DeliveryMethod = "pending", input.RunID, ""
	sessions[key] = session
	if err = writeSessionsTx(ctx, tx, input.ChatID, sessions); err != nil {
		return service.PreparedRun{}, err
	}
	return prepared, tx.Commit()
}

// updateRunSession ignores callbacks from a replaced run or branch. The token
// comparison and update share a transaction, so late completion cannot make a
// different native session resumable.
func (s runStore) updateRunSession(ctx context.Context, run service.RunReference, update func(*sql.Tx, *sessionState, int64) error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	branch, tail, sessions, err := readSessions(ctx, tx, run.ChatID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	key := sessionKey(run.Provider, run.AccountID)
	session := sessions[key]
	if branch != run.BranchID || run.RunID == "" || session.RunID != run.RunID {
		return false, nil
	}
	if err = update(tx, &session, tail); err != nil {
		return false, err
	}
	if session.Recovering && sessions[key].State == "accepted" && session.State == "ready" {
		delete(sessions, sessionKey(run.Provider, ""))
		session.Recovering = false
	}
	if session == (sessionState{}) {
		delete(sessions, key)
	} else {
		sessions[key] = session
	}
	if err = writeSessionsTx(ctx, tx, run.ChatID, sessions); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// RecordRunInput records how the pending run's input was delivered. It fails
// unless the run is current and pending.
func (s runStore) RecordRunInput(ctx context.Context, run service.RunReference, method string) error {
	if method == "" {
		return errors.New("run input delivery method is required")
	}
	current, err := s.updateRunSession(ctx, run, func(_ *sql.Tx, session *sessionState, _ int64) error {
		if session.State != "pending" {
			return errors.New("run is not pending input delivery")
		}
		session.DeliveryMethod = method
		return nil
	})
	if err == nil && !current {
		return errors.New("run is not pending input delivery")
	}
	return err
}

// AcceptRunInput records the provider's evidence that the run's recorded
// input was accepted, and the native session it names. Callbacks from a
// replaced run are ignored.
func (s runStore) AcceptRunInput(ctx context.Context, run service.RunReference, evidence service.InputAcceptance) error {
	if evidence.Evidence == "" {
		return errors.New("input acceptance requires provider evidence")
	}
	_, err := s.updateRunSession(ctx, run, func(_ *sql.Tx, session *sessionState, _ int64) error {
		if session.State == "accepted" {
			return nil
		}
		if session.State != "pending" || session.DeliveryMethod == "" {
			return errors.New("run input was not recorded before acceptance")
		}
		if session.ForkFromSessionID != "" && (evidence.NativeSessionID == "" || evidence.NativeSessionID == session.ForkFromSessionID) {
			return errors.New("native fork did not identify a new session")
		}
		session.State = "accepted"
		if evidence.NativeSessionID != "" {
			session.NativeSessionID = evidence.NativeSessionID
		}
		// The safe bookmark moves only when this accepted run completes.
		return nil
	})
	return err
}

// FinishRun records how the run ended. A completed, accepted run makes its
// native session resumable through the branch's end and may save a native
// checkpoint; any other outcome leaves the session uncertain, and a failed
// handoff export restores the state from before it.
func (s runStore) FinishRun(ctx context.Context, run service.RunReference, outcome service.RunOutcome) error {
	_, err := s.updateRunSession(ctx, run, func(tx *sql.Tx, session *sessionState, tail int64) error {
		// A failed export never contacted the receiver. Preserve its safe bookmark,
		// or let a new branch inherit its checkpoint again on retry.
		if session.State == "pending" && session.BeforeHandoff != "" && (session.DeliveryMethod == "" || session.DeliveryMethod == service.StagedContextDelivery()) {
			if session.ForkFromSessionID != "" {
				*session = sessionState{}
			} else {
				session.State = session.BeforeHandoff
				session.BeforeHandoff, session.RunID, session.DeliveryMethod = "", "", ""
			}
			return nil
		}
		session.BeforeHandoff = ""
		if outcome.NativeSessionID != "" {
			session.NativeSessionID = outcome.NativeSessionID
		}
		if outcome.Status == "completed" && session.State == "accepted" && session.NativeSessionID != "" && session.NativeSessionID != session.ForkFromSessionID {
			session.ContextTokens = outcome.ContextTokens
			if outcome.NativeCheckpoint != "" {
				var err error
				tail, err = s.saveNativeCheckpoint(ctx, tx, run, *session, tail, outcome.NativeCheckpoint)
				if err != nil {
					return err
				}
			}
			session.State, session.HistoryThroughSeq = "ready", tail
		} else {
			session.State = "uncertain"
			if session.Recovering && session.ForkFromSessionID == "" && outcome.Status == "unverified" {
				session.State = "unverified"
			}
		}
		session.RunID, session.DeliveryMethod = "", ""
		session.ForkFromSessionID = ""
		return nil
	})
	return err
}

// readPortableHistory returns the events another agent can be given as
// history: the user, assistant text, tool, and attachment events of branch's
// lineage after after and through through, without raw or native payloads and
// with recovered sender fields. With requireEvidence, user input and
// attachments count only when their turn shows the agent received them.
func readPortableHistory(ctx context.Context, q sqlQuerier, branch string, after, through int64, requireEvidence bool) ([]service.Event, error) {
	var evidence string
	if requireEvidence {
		// A failed send also has a UI user row. Include its input only when the
		// retained part of that turn contains a receipt or actual provider work.
		evidence = ` AND (r.event_type NOT IN ('user','attachment') OR ` + chat.TurnHasEvidenceSQL + `)`
	}
	rows, err := q.QueryContext(ctx, chat.LineageSQL+`SELECT r.seq,
 json_remove(CASE WHEN r.sender_fields IS NULL THEN r.payload_json
 ELSE json_patch(r.payload_json,r.sender_fields) END,'$.raw','$.native')
 FROM lineage l JOIN events r ON r.branch_id=l.id
 WHERE r.seq<=l.max_seq AND r.seq>?
 AND r.event_type IN ('user','assistant_text','tool_use_start','tool_use_end','attachment')
 `+evidence+` ORDER BY r.seq`, branch, through, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return decodeEventRows(rows)
}

// Resolve only provenance and the native boundary. A switch never needs to
// decode tool outputs or replay the full event range to discover its giver.
func handoffSource(ctx context.Context, q sqlQuerier, run service.PreparedRun, sessions map[string]sessionState) (*service.NativeSource, error) {
	h := run.History
	if h.AfterSeq == h.ThroughSeq {
		return nil, nil
	}
	var seq int64
	var outputBranch string
	var src service.NativeSource
	var userProvider service.Provider
	var userAccount, userModel string
	err := q.QueryRowContext(ctx, chat.LineageSQL+`
 , last_output AS (
   SELECT l.id AS branch_id, (
     SELECT e.seq FROM events e WHERE e.branch_id=l.id AND e.seq<=l.max_seq AND e.seq>?
     AND `+chat.HandoffEvidenceSQL+` ORDER BY e.seq DESC LIMIT 1
   ) AS seq FROM lineage l ORDER BY seq DESC LIMIT 1
 ), last_user AS (
   SELECT l.id AS branch_id, (
     SELECT e.seq FROM events e WHERE e.branch_id=l.id AND e.seq<=min(l.max_seq,(SELECT seq FROM last_output))
     AND e.event_type='user' ORDER BY e.seq DESC LIMIT 1
   ) AS seq FROM lineage l ORDER BY seq DESC LIMIT 1
 )
 SELECT o.branch_id, o.seq,
  coalesce(json_extract(o.sender_fields,'$.provider'),json_extract(o.payload_json,'$.provider'),''),
  coalesce(json_extract(o.sender_fields,'$.accountId'),json_extract(o.payload_json,'$.accountId'),''),
  coalesce(json_extract(u.sender_fields,'$.provider'),json_extract(u.payload_json,'$.provider'),''),
  coalesce(json_extract(u.sender_fields,'$.accountId'),json_extract(u.payload_json,'$.accountId'),''),
  coalesce(json_extract(u.sender_fields,'$.model'),json_extract(u.payload_json,'$.model'),'')
 FROM last_output JOIN events o USING(branch_id,seq)
 LEFT JOIN last_user ON true LEFT JOIN events u ON u.branch_id=last_user.branch_id AND u.seq=last_user.seq`, h.BranchID, h.ThroughSeq, h.AfterSeq).Scan(
		&outputBranch, &seq, &src.Provider, &src.AccountID, &userProvider, &userAccount, &userModel)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if src.Provider == "" {
		src.Provider = userProvider
	}
	if src.Provider == userProvider {
		if src.AccountID == "" {
			src.AccountID = userAccount
		}
		if src.AccountID == userAccount {
			src.Model = userModel
		}
	}
	if src.Provider == "" {
		// Old event logs may have no sender fields. The migration explicitly
		// assigned their imported prefix to one session. Use that association
		// only when one saved mapping covers this boundary.
		for key, state := range sessions {
			if state.NativeSessionID == "" || state.HistoryThroughSeq < seq || state.HistoryThroughSeq > h.ThroughSeq {
				continue
			}
			var owner [2]string
			if err = json.Unmarshal([]byte(key), &owner); err != nil {
				return nil, err
			}
			if src.Provider != "" {
				return nil, errors.New("multiple native sessions cover unattributed history")
			}
			src.Provider, src.AccountID = service.Provider(owner[0]), owner[1]
		}
		if src.Provider == "" {
			// Pre-bookmark, single-harness chats can still recover their own visible history.
			meta, _, err := readMeta(ctx, q, run.ChatID)
			if err != nil {
				return nil, err
			}
			if len(meta.Sessions) == 1 && meta.SessionID(run.Provider) != "" && meta.AccountID == run.AccountID {
				return nil, nil
			}
			return nil, errors.New("cannot identify the native giver for the retained conversation")
		}
	}
	if src.Provider == run.Provider && src.AccountID == run.AccountID {
		return nil, nil
	}
	saved, err := retainedNativeCheckpoint(ctx, q, h.BranchID, h.ThroughSeq, src.Provider, src.AccountID)
	if err != nil {
		return nil, err
	}
	session := sessions[sessionKey(src.Provider, src.AccountID)]
	src.EvidenceSeq = seq
	if saved.ThroughSeq >= seq {
		src.NativeThroughSeq = saved.ThroughSeq
		src.SessionID, src.ConversationID, src.Checkpoint = saved.SessionID, saved.ConversationID, saved.Cursor
	} else if (session.State == "ready" || session.State == "legacy_assumed") && session.RunID == "" && session.HistoryThroughSeq >= seq && session.HistoryThroughSeq <= h.ThroughSeq {
		src.NativeThroughSeq = session.HistoryThroughSeq
		src.SessionID, src.ConversationID = session.NativeSessionID, session.NativeConversationID
	} else if src.Provider == chat.ProviderClaude && session.RunID == "" && (session.State == "uncertain" || session.State == "") {
		checkpoint, err := interruptedClaudeCheckpoint(ctx, q, outputBranch, seq, src.AccountID, session)
		if err != nil {
			return nil, err
		}
		if checkpoint.SessionID != "" {
			src.NativeThroughSeq = seq
		}
		src.SessionID, src.ConversationID, src.Checkpoint = checkpoint.SessionID, checkpoint.ConversationID, checkpoint.Cursor
	}
	if src.SessionID == "" && saved.ThroughSeq > h.AfterSeq {
		src.SessionID, src.ConversationID, src.Checkpoint = saved.SessionID, saved.ConversationID, saved.Cursor
		src.NativeThroughSeq = saved.ThroughSeq
	}
	if src.SessionID != "" && src.ConversationID == "" {
		src.ConversationID = string(run.ChatID)
	}
	return &src, nil
}

// A top-level tool result or quota receipt can bound an export without making
// the failed turn resumable. After a rewind, verify the session within the
// retained turn. A resumed Claude session emits init without a session update.
func interruptedClaudeCheckpoint(ctx context.Context, q sqlQuerier, branch string, seq int64, account string, session sessionState) (nativeCheckpoint, error) {
	var checkpoint nativeCheckpoint
	err := q.QueryRowContext(ctx, `WITH last_output AS (
		SELECT branch_id,seq,turn_id,turn_ordinal,event_type,coalesce(payload_json -> '$.native.payload',payload_json -> '$.raw') AS msg
		FROM events WHERE branch_id=? AND seq=? AND event_type IN ('tool_use_end','provider_event')
	)
	SELECT msg ->> '$.session_id', coalesce(nullif(?,''),b.chat_id), msg ->> '$.uuid'
	FROM last_output o JOIN branches b ON b.id=o.branch_id
	WHERE msg ->> '$.session_id'<>'' AND msg ->> '$.uuid'<>'' AND coalesce(msg ->> '$.parent_tool_use_id','')=''
	AND ((o.event_type='tool_use_end' AND msg ->> '$.type'='user') OR
	     (o.event_type='provider_event' AND msg ->> '$.type'='assistant' AND msg ->> '$.is_api_error_message'=1))
	AND msg ->> '$.session_id'=coalesce(nullif(?,''),(
		SELECT CASE s.event_type WHEN 'session' THEN s.payload_json ->> '$.sessionId'
		       ELSE coalesce(s.payload_json -> '$.native.payload',s.payload_json -> '$.raw') ->> '$.session_id' END
		FROM events s
		WHERE s.branch_id=o.branch_id AND s.turn_ordinal=o.turn_ordinal AND s.turn_id=o.turn_id AND s.turn_id<>''
		AND s.seq<o.seq AND (s.event_type='session' OR (
			s.event_type='system' AND s.payload_json ->> '$.subtype'='init'
			AND coalesce(s.payload_json ->> '$.native.payload.parent_tool_use_id',s.payload_json ->> '$.raw.parent_tool_use_id','')=''
		))
		AND coalesce(s.sender_fields ->> '$.provider',s.payload_json ->> '$.provider')='claude'
		AND coalesce(s.sender_fields ->> '$.accountId',s.payload_json ->> '$.accountId','')=?
		ORDER BY (s.event_type='session') DESC, s.seq DESC LIMIT 1))`, branch, seq, session.NativeConversationID, session.NativeSessionID, account).
		Scan(&checkpoint.SessionID, &checkpoint.ConversationID, &checkpoint.Cursor)
	if errors.Is(err, sql.ErrNoRows) {
		return nativeCheckpoint{}, nil
	}
	return checkpoint, err
}
